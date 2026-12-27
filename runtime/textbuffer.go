// textbuffer.go — Text cell buffer for rendering text in the Ebitengine window.
//
// When the Ebitengine window is open, this buffer captures text output (via the
// stdout interceptor) and provides a grid of character cells. In SCREEN 0 (text
// mode), the Ebitengine Draw() method renders the cells using the CP437 bitmap
// font. In graphics modes (SCREEN 1-13), characters are rendered directly into
// the framebuffer as they are written, matching QBasic's behavior.

package runtime

import (
	"sync"
	"sync/atomic"
)

// TextCell represents a single character cell in the text buffer.
type TextCell struct {
	Char byte // CP437 character code
	Fg   byte // foreground color index
	Bg   byte // background color index
}

// TextBuffer holds a grid of text cells with cursor state.
type TextBuffer struct {
	mu           sync.Mutex
	Cols, Rows   int          // dimensions (default 80x25)
	Cells        [][]TextCell // [row][col]
	CursorR      int          // 0-based cursor row
	CursorC      int          // 0-based cursor column
	CurFg, CurBg byte         // current color state
	full         bool         // the last row is full: the next character goes to a new row
	changed      bool         // since the window converted the cells
	top, bottom  int          // 0-based first and last row of the scroll region (VIEW PRINT)
}

// TextBuf is the package-level text buffer instance, created when the
// text writer is installed (any SCREEN mode with the Ebitengine window open).
// The BASIC goroutine replaces it while the other goroutines use it.
var TextBuf atomic.Pointer[TextBuffer]

// NewTextBuffer allocates a text buffer of the given dimensions,
// filled with spaces using fg=7 (light gray) and bg=0 (black).
func NewTextBuffer(cols, rows int) *TextBuffer {
	tb := &TextBuffer{
		Cols:  cols,
		Rows:  rows,
		CurFg: 7,
		CurBg: 0,

		bottom: rows - 2, // text scrolls above the last row, which stays free
	}
	tb.Cells = make([][]TextCell, rows)
	for r := range tb.Cells {
		tb.Cells[r] = make([]TextCell, cols)
		for c := range tb.Cells[r] {
			tb.Cells[r][c] = TextCell{Char: ' ', Fg: 7, Bg: 0}
		}
	}
	return tb
}

// Clear resets all cells to spaces and moves the cursor to the top-left of the
// scroll region.
func (tb *TextBuffer) Clear() {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.changed = true
	for r := range tb.Cells {
		for c := range tb.Cells[r] {
			tb.Cells[r][c] = TextCell{Char: ' ', Fg: tb.CurFg, Bg: tb.CurBg}
		}
	}
	tb.CursorR = tb.top
	tb.CursorC = 0
	tb.full = false
}

// clearRegion resets the cells of the scroll region to spaces.
func (tb *TextBuffer) clearRegion() {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.changed = true
	for _, row := range tb.Cells[tb.top : tb.bottom+1] {
		for c := range row {
			row[c] = TextCell{Char: ' ', Fg: tb.CurFg, Bg: tb.CurBg}
		}
	}
}

// setRegion limits scrolling to the 0-based rows top to bottom and moves the
// cursor to the start of the first one.
func (tb *TextBuffer) setRegion(top, bottom int) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.top = min(max(top, 0), tb.Rows-1)
	tb.bottom = min(max(bottom, tb.top), tb.Rows-1)
	tb.CursorR, tb.CursorC = tb.top, 0
	tb.full = false
}

// SetCursor moves the cursor to the given 0-based row and column.
func (tb *TextBuffer) SetCursor(row, col int) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	if row < 0 {
		row = 0
	}
	if row >= tb.Rows {
		row = tb.Rows - 1
	}
	if col < 0 {
		col = 0
	}
	if col >= tb.Cols {
		col = tb.Cols - 1
	}
	tb.CursorR = row
	tb.CursorC = col
	tb.full = false
}

// SetColor sets the current foreground and background color indices.
func (tb *TextBuffer) SetColor(fg, bg byte) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.CurFg = fg
	tb.CurBg = bg
}

// changeColor is SetColor without a color that is negative.
func (tb *TextBuffer) changeColor(fg, bg int) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	if fg >= 0 {
		tb.CurFg = byte(fg)
	}
	if bg >= 0 {
		tb.CurBg = byte(bg)
	}
}

// PutChar writes a character at the current cursor position and advances the cursor.
// Handles control characters: \n (newline), \r (carriage return), \t (tab).
func (tb *TextBuffer) PutChar(ch byte) {
	tb.mu.Lock()
	defer tb.mu.Unlock()
	tb.putCharLocked(ch)
}

// putCharLocked is the internal implementation (caller must hold tb.mu).
func (tb *TextBuffer) putCharLocked(ch byte) {
	tb.changed = true
	if tb.full {
		tb.full = false
		if ch != '\r' && ch != '\b' {
			tb.nextRowLocked()
		}
	}
	switch ch {
	case '\n':
		tb.nextRowLocked()
	case '\r':
		tb.CursorC = 0
	case '\t':
		// Advance to next 8-column tab stop.
		target := (tb.CursorC/8 + 1) * 8
		for tb.CursorC < target && tb.CursorC < tb.Cols {
			tb.Cells[tb.CursorR][tb.CursorC] = TextCell{Char: ' ', Fg: tb.CurFg, Bg: tb.CurBg}
			tb.renderCellToFB(tb.CursorR, tb.CursorC, ' ', tb.CurFg, tb.CurBg)
			tb.CursorC++
		}
		if tb.CursorC >= tb.Cols {
			tb.nextRowLocked()
		}
	case '\b':
		// Backspace: one column back, also to the end of the row before.
		if tb.CursorC > 0 {
			tb.CursorC--
		} else if tb.CursorR > tb.top {
			tb.CursorR--
			tb.CursorC = tb.Cols - 1
		} else { // the row before has scrolled away
			tb.CursorC = tb.Cols - 1
		}
	case '\a': // the bell does not move the cursor
	default:
		// Printable character.
		if tb.CursorR < tb.Rows && tb.CursorC < tb.Cols {
			tb.Cells[tb.CursorR][tb.CursorC] = TextCell{Char: ch, Fg: tb.CurFg, Bg: tb.CurBg}
			tb.renderCellToFB(tb.CursorR, tb.CursorC, ch, tb.CurFg, tb.CurBg)
		}
		tb.CursorC++
		switch {
		case tb.CursorC < tb.Cols:
		case tb.CursorR == tb.bottom || tb.CursorR == tb.Rows-1:
			tb.full = true // a full last row does not scroll yet
		default:
			tb.nextRowLocked()
		}
	}
}

// renderCellToFB renders a character glyph into the graphics framebuffer.
// Called when in a graphics SCREEN mode (not SCREEN 0 text mode) so that
// PRINT/INPUT text appears in the Ebitengine window, matching QBasic behavior.
// No-op in text mode (SCREEN 0) or when no framebuffer is active.
func (tb *TextBuffer) renderCellToFB(row, col int, ch, fg, bg byte) {
	if gfxTextMode.Load() || !gfxActive.Load() {
		return
	}
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	s := CurrentScreen
	if s == nil || s.Framebuffer == nil {
		return
	}
	fg, bg = s.textColors(fg, bg)
	// Calculate character cell height: screenHeight / textRows.
	// QBasic uses different font heights per mode (e.g. 14px for SCREEN 9,
	// 8px for SCREEN 13). We scale the 8×16 font to fit.
	charH := s.Height / tb.Rows
	if charH < 1 {
		charH = 1
	}
	charW := 8
	px := col * charW
	py := row * charH

	DrawCharToFramebuffer(s.Framebuffer, s.Width, s.Height, px, py, charH, ch, fg, bg)
}

// textColors limits the colors of a text cell to the colors of the mode, so that
// the default color 7 is visible in modes with 2 or 4 colors.
func (s *Screen) textColors(fg, bg byte) (byte, byte) {
	last := byte(s.Colors - 1)
	visible := min(fg, last)
	if bg > last || bg == visible && bg != fg {
		bg = 0
	}
	return visible, bg
}

// nextRowLocked moves the cursor to the start of the next row. In the last row of
// the scroll region the region scrolls instead, and in the last row of the screen
// the cursor also goes back to that row.
func (tb *TextBuffer) nextRowLocked() {
	tb.CursorC = 0
	if tb.CursorR == tb.bottom || tb.CursorR == tb.Rows-1 {
		tb.CursorR = tb.bottom
		tb.scrollUpLocked()
	} else {
		tb.CursorR++
	}
}

// scrollUpLocked shifts the rows of the scroll region up by one and clears the
// last one, in the cells and in the framebuffer.
func (tb *TextBuffer) scrollUpLocked() {
	for r := tb.top + 1; r <= tb.bottom; r++ {
		copy(tb.Cells[r-1], tb.Cells[r])
	}
	bottom := tb.Cells[tb.bottom]
	for c := range bottom {
		bottom[c] = TextCell{Char: ' ', Fg: tb.CurFg, Bg: tb.CurBg}
	}
	tb.scrollFB()
}

// scrollFB moves the pixels of the scroll region up by one text row. Like
// renderCellToFB, it does nothing without a graphics mode in the window.
func (tb *TextBuffer) scrollFB() {
	if gfxTextMode.Load() || !gfxActive.Load() {
		return
	}
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	s := CurrentScreen
	if s == nil || s.Framebuffer == nil {
		return
	}
	_, bg := s.textColors(tb.CurFg, tb.CurBg)
	charH := max(s.Height/tb.Rows, 1)
	end := min((tb.bottom+1)*charH, s.Height)
	for y := tb.top * charH; y < end; y++ {
		if y+charH < end {
			copy(s.Framebuffer[y], s.Framebuffer[y+charH])
			continue
		}
		for x := range s.Framebuffer[y] {
			s.Framebuffer[y][x] = bg
		}
	}
}
