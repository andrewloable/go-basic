package runtime

import (
	"fmt"
	"hash/maphash"
	"math"
	"os"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	// gfxMu protects the framebuffer and its palette, the CurrentScreen pointer
	// and gfxResize. The BASIC goroutine, the Ebitengine loop and the reader
	// goroutine of the text writer share them. The other fields of Screen belong
	// to the BASIC goroutine, or do not change after ScreenMode. Only the BASIC
	// goroutine writes CurrentScreen, so it may read the pointer without the lock.
	//
	// Rules, because a mutex is not reentrant:
	//   - The exported drawing functions lock it, once per statement. The helpers
	//     (pset, bresenhamLine, toScreen, ...) never do.
	//   - Unlock with defer: ON ERROR can trap a panic, and the program goes on.
	//   - Do not print or lock a TextBuffer while holding it. The reader goroutine
	//     holds TextBuffer.mu when it locks gfxMu, and it must be able to empty
	//     the pipe behind os.Stdout.
	gfxMu sync.Mutex

	// gfxChanged is true if the framebuffer, its palette or CurrentScreen has
	// changed since the window converted it. gfxMu protects it.
	gfxChanged bool

	// gfxWindowCreated is true once runWindow has been called.
	// It stays true forever since runWindow can only be called once per process.
	gfxWindowCreated atomic.Bool

	// gfxActive is true when a graphics SCREEN mode (>0) is active.
	// When false (text mode), the window shows black but the window stays open.
	gfxActive atomic.Bool

	// gfxTextMode is true when SCREEN 0 is being rendered in the Ebitengine window.
	// In this mode, the TextBuffer is rendered instead of the framebuffer.
	gfxTextMode atomic.Bool

	// gfxExiting is set when the BASIC program finishes execution,
	// so that WindowClosing tells the window to end.
	gfxExiting atomic.Bool

	// gfxResize is the pending resize request of the BASIC goroutine, or nil.
	// The window applies it on the main thread. gfxMu protects it.
	gfxResize *resizeRequest

	// gfxKeyBuf is a channel-based key buffer fed by the window with WindowKey.
	// The BASIC goroutine reads from it via InkeyFromGraphics().
	gfxKeyBuf = make(chan string, 64)

	// gfxStartReq is used by OpenGraphicsWindow to signal the main thread
	// (which runs RunMain) to start the Ebitengine window the first time.
	gfxStartReq = make(chan gfxStartRequest, 1)

	// mainDone is closed when the BASIC program finishes execution.
	mainDone = make(chan struct{})
)

// runWindow opens the window for a SCREEN mode and returns when it is closed. It
// is nil if the program was built without the package runtime/window.
var runWindow func(width, height, mode int) error

// RegisterWindow is called by the package runtime/window when the program
// starts. run is called at most once, on the main thread.
//
// The runtime does not import that package, because its graphics library needs
// a display as soon as the program starts. The generated code of a program that
// uses graphics does. The window reads its state with the functions Window...
func RegisterWindow(run func(width, height, mode int) error) { runWindow = run }

// noWindow reports whether the program cannot open a window: in headless mode,
// or without the package runtime/window.
func noWindow() bool { return GraphicsHeadless || runWindow == nil }

// WindowClosing reports whether the program has ended, so that the window must
// close.
func WindowClosing() bool { return gfxExiting.Load() }

// WindowActive reports whether the window shows the screen and takes keys.
// Otherwise it is black.
func WindowActive() bool { return gfxActive.Load() }

// WindowResize returns the size and the SCREEN mode that the window must change
// to. ok is false if there is no change since the last call.
func WindowResize() (width, height, mode int, ok bool) {
	req := takeResize()
	if req == nil {
		return 0, 0, 0, false
	}
	return req.width, req.height, req.mode, true
}

// WindowKey adds a key, in the form of INKEY$ or a UTF-8 character, to the key
// buffer. The key is lost
// if the buffer is full.
func WindowKey(key string) {
	select {
	case gfxKeyBuf <- keyChar(key):
	default:
	}
}

// WindowPixels returns the picture as RGBA pixels for a window of the given size,
// or nil if there is nothing to show. If changed is false, it is the picture of the
// last call again. The slice is valid until the next call; only the window may call
// it.
func WindowPixels(width, height int) (pixels []byte, changed bool) {
	windowPicture.drawn = false
	switch {
	case width <= 0 || height <= 0 || !gfxActive.Load():
		return nil, false
	case gfxTextMode.Load():
		pixels = textPixels(width, height)
	default:
		pixels = framebufferPixels(width, height)
	}
	return pixels, windowPicture.drawn
}

// windowPicture is the last result of WindowPixels. source is the Screen or the
// TextBuffer that it shows.
var windowPicture struct {
	pixels        []byte
	width, height int
	source        any
	drawn         bool // the last call of WindowPixels has drawn it
}

// pictureOf returns the pixels of windowPicture. draw is true if the caller must
// draw source there, because it has changed or another picture is there; the
// pixels are empty then.
func pictureOf(source any, width, height int, changed bool) (pixels []byte, draw bool) {
	p := &windowPicture
	if !changed && p.source == source && p.width == width && p.height == height {
		return p.pixels, false
	}
	if n := width * height * 4; len(p.pixels) != n {
		p.pixels = make([]byte, n)
	} else {
		clear(p.pixels)
	}
	p.source, p.width, p.height, p.drawn = source, width, height, true
	return p.pixels, true
}

// resizeRequest asks for a window for the given SCREEN mode.
type resizeRequest struct{ width, height, mode int }

// requestResize replaces the pending resize request.
func requestResize(width, height, mode int) {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxResize = &resizeRequest{width, height, mode}
}

// takeResize returns the pending resize request, or nil, and removes it.
func takeResize() *resizeRequest {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	req := gfxResize
	gfxResize = nil
	return req
}

// framebufferPixels returns the framebuffer as RGBA pixels for an image of the
// given size, or nil if there is no framebuffer. It locks gfxMu.
func framebufferPixels(screenW, screenH int) []byte {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	fb := CurrentScreen.Framebuffer
	pal := CurrentScreen.Palette
	if len(fb) == 0 || len(pal) == 0 {
		return nil
	}
	pixels, draw := pictureOf(CurrentScreen, screenW, screenH, gfxChanged)
	gfxChanged = false
	if !draw {
		return pixels
	}
	fbH := len(fb)
	fbW := len(fb[0])

	// Copy framebuffer into the pixel buffer, clamping to the smaller dimensions.
	copyW := fbW
	if copyW > screenW {
		copyW = screenW
	}
	copyH := fbH
	if copyH > screenH {
		copyH = screenH
	}

	for y := 0; y < copyH; y++ {
		row := fb[y]
		for x := 0; x < copyW; x++ {
			idx := int(row[x])
			if idx >= len(pal) {
				idx = 0
			}
			c := pal[idx]
			off := (y*screenW + x) * 4
			pixels[off] = c.R
			pixels[off+1] = c.G
			pixels[off+2] = c.B
			pixels[off+3] = 0xFF
		}
	}
	return pixels
}

// textPixels renders the TextBuffer contents using the CP437 bitmap font, as RGBA
// pixels for an image of the given size. It returns nil if there is no TextBuffer.
func textPixels(pixW, pixH int) []byte {
	tb := TextBuf.Load()
	if tb == nil {
		return nil
	}

	const charW = 8
	const charH = 16

	tb.mu.Lock()
	pixels, draw := pictureOf(tb, pixW, pixH, tb.changed)
	tb.changed = false
	if !draw {
		tb.mu.Unlock()
		return pixels
	}
	cols := tb.Cols
	rows := tb.Rows
	// Take a snapshot of cells to minimize lock time.
	cellsCopy := make([][]TextCell, rows)
	for r := 0; r < rows; r++ {
		cellsCopy[r] = make([]TextCell, cols)
		copy(cellsCopy[r], tb.Cells[r])
	}
	tb.mu.Unlock()

	// Use the standard 16-color CGA/EGA palette.
	pal := defaultPalette(16)

	// Render cells that fit within the screen bounds.
	for r := 0; r < rows; r++ {
		if r*charH >= pixH {
			break
		}
		for c := 0; c < cols; c++ {
			if c*charW >= pixW {
				break
			}
			cell := cellsCopy[r][c]
			fg := pal[cell.Fg%16]
			bg := pal[cell.Bg%16]
			DrawCharToPixels(pixels, pixW, c*charW, r*charH, cell.Char, fg, bg)
		}
	}

	return pixels
}

// gfxStartRequest carries the parameters for starting a graphics window.
type gfxStartRequest struct {
	width, height, mode int
	ready               chan struct{}
}

// startGraphicsWindow launches the Ebitengine window on the main OS thread.
// Called once and blocks for the entire program lifetime.
func startGraphicsWindow(req gfxStartRequest) {
	gfxWindowCreated.Store(true)
	gfxActive.Store(true)
	close(req.ready)

	if err := runWindow(req.width, req.height, req.mode); err != nil {
		RestoreTerminal()
		fmt.Fprintln(os.Stderr, "graphics window:", err)
		os.Exit(1)
	}
}

// exitOnBasicError ends the program with a message and exit code 1 when a
// BASIC error was not trapped. It must be deferred. The deferred calls of the
// program itself have run by then, so its open files are closed.
func exitOnBasicError() {
	r := recover()
	resetTerminal() // INKEY$ may have changed it; also when the program ends normally
	if r == nil {
		return
	}
	err := asBasicError(r)
	if _, isFault := r.(goruntime.Error); err == nil || isFault && os.Getenv("GOBASIC_DEBUG") == "1" {
		panic(r) // with the Go stack trace
	}
	fmt.Fprintln(os.Stderr, err.Error())
	if gfxWindowCreated.Load() { // show the message there too
		if Out.col > 0 {
			Out.Newline()
		}
		Out.Item(err.Error())
	}
	EndProgram(true)
	UninstallTextWriter()
	os.Exit(1)
}

// EndProgram does what the program needs before it ends: it waits for the end of the
// sound, and gives the terminal back. With wait, for END but not for SYSTEM, it also
// waits for a key in the window, so that the last picture can be seen. The user can
// close the window instead: PRINT # and PUT have written their data to the files by then.
func EndProgram(wait bool) {
	WaitSound()
	if wait && gfxWindowCreated.Load() {
		syncText()
		if screenSum() != seenScreen {
			for len(gfxKeyBuf) > 0 { // typed before the end
				<-gfxKeyBuf
			}
			gfxEnded.Store(true)
			<-gfxKeyBuf
		}
	}
	resetTerminal()
}

// gfxEnded tells the window that the program has ended and waits for a key.
var gfxEnded atomic.Bool

// WindowEnded reports whether the program has ended and only waits for a key.
func WindowEnded() bool { return gfxEnded.Load() }

// seenScreen is the screenSum when the program got the last key from the window. A
// program that has waited for a key itself after its last output, does not wait again.
var seenScreen uint64

var screenSeed = maphash.MakeSeed()

// screenSum returns a number for what the window shows.
func screenSum() uint64 {
	var h maphash.Hash
	h.SetSeed(screenSeed)
	for _, row := range CurrentScreen.Framebuffer {
		h.Write(row)
	}
	if tb := TextBuf.Load(); tb != nil {
		tb.mu.Lock()
		defer tb.mu.Unlock()
		for _, row := range tb.Cells {
			for _, c := range row {
				h.Write([]byte{c.Char, c.Fg, c.Bg})
			}
		}
	}
	return h.Sum64()
}

// RunMain runs the BASIC program in a goroutine while keeping the main OS
// thread available for Ebitengine window creation (required by macOS).
// The generated main() should call rt.RunMain(basicMain).
func RunMain(basicProgram func()) {
	go watchStack()
	catchInterrupt() // Go writes all its stacks for Ctrl-\
	if noWindow() {
		// In headless mode or without the package runtime/window, no window will ever be created. Run directly.
		defer exitOnBasicError()
		basicProgram()
		EndProgram(true)
		return
	}

	go func() {
		defer exitOnBasicError()
		basicProgram()
		EndProgram(true)
		// Clean up text writer if active before exiting.
		UninstallTextWriter()
		// Signal the Ebitengine window to exit and the main thread to stop.
		gfxExiting.Store(true)
		close(mainDone)
	}()

	// Main thread: wait for graphics window request or program exit.
	select {
	case req := <-gfxStartReq:
		// Start the Ebitengine window (blocks for program lifetime).
		startGraphicsWindow(req)
		RestoreTerminal() // the user may have closed the window
	case <-mainDone:
		// Program finished without ever using graphics.
		return
	}
}

// GraphicsHeadless disables window creation. Set to true in tests or CI.
var GraphicsHeadless bool

func init() {
	// Detect test/CI environments and disable window creation.
	if os.Getenv("GOBASIC_HEADLESS") == "1" {
		GraphicsHeadless = true
		return
	}
	// Auto-detect go test: the test binary sets -test.v or -test.run flags.
	for _, arg := range os.Args {
		if len(arg) > 5 && arg[:6] == "-test." {
			GraphicsHeadless = true
			return
		}
	}
}

// OpenGraphicsWindow activates graphics rendering for the current screen mode.
// On the first call, it starts the Ebitengine window on the main thread.
// On subsequent calls, it resizes the existing window.
// No-op in headless mode (tests, CI), when GOBASIC_HEADLESS=1 is set, or
// without the package runtime/window.
func OpenGraphicsWindow() {
	if noWindow() {
		return
	}
	s := CurrentScreen
	if s.Mode == 0 || s.Framebuffer == nil {
		return
	}

	if gfxWindowCreated.Load() {
		// Window already exists — resize and reactivate.
		requestResize(s.Width, s.Height, s.Mode)
		gfxActive.Store(true)
		return
	}

	// First time: send request to main thread to start RunGame.
	ready := make(chan struct{})
	gfxStartReq <- gfxStartRequest{
		width:  s.Width,
		height: s.Height,
		mode:   s.Mode,
		ready:  ready,
	}
	<-ready // Wait for the window to be ready before returning.
}

// CloseGraphicsWindow deactivates graphics rendering (for SCREEN 0 / text mode).
// The Ebitengine window stays open but shows black. RunGame is NOT terminated.
func CloseGraphicsWindow() {
	gfxActive.Store(false)
}

// SetPaletteEntry remaps a palette index to a custom RGB color (PALETTE statement).
func SetPaletteEntry(index int, r, g, b uint8) {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	s := CurrentScreen
	if index >= 0 && index < len(s.Palette) {
		s.Palette[index] = Color{r, g, b}
	}
}

// PaletteRemap remaps a palette index using an EGA color number (0-63).
// This is the standard QBasic PALETTE statement: PALETTE index, egaColor.
// See egaToRGB. The CGA modes and SCREEN 7 and 8 have only the colors 0 to 15 of the
// standard palette.
// In the VGA modes 11 to 13 the color is red + 256*green + 65536*blue, each from
// 0 to 63; another value is error 5.
// In every mode -1 changes nothing, and a color or an attribute that the mode does
// not have is error 5.
func PaletteRemap(index, egaColor int) {
	if index < 0 || index >= CurrentScreen.Colors || egaColor < -1 {
		Raise(5)
	}
	if egaColor == -1 {
		return
	}
	if CurrentScreen.Mode >= 11 {
		r, g, b := egaColor&0xFF, egaColor>>8&0xFF, egaColor>>16
		if max(r, g, b) > 63 {
			Raise(5)
		}
		SetPaletteEntry(index, uint8(r*255/63), uint8(g*255/63), uint8(b*255/63))
		return
	}
	if egaColor > 63 {
		Raise(5)
	}
	if CurrentScreen.Mode < 9 {
		if egaColor < 16 {
			c := defaultPalette(16)[egaColor]
			SetPaletteEntry(index, c.R, c.G, c.B)
		}
		return
	}
	r, g, b := egaToRGB(egaColor)
	SetPaletteEntry(index, r, g, b)
}

// PaletteUsing implements PALETTE USING: arr has a color for each attribute of
// the mode, and -1 leaves an attribute unchanged. A too small array is error 5.
func PaletteUsing[T SpriteElement](arr []T) {
	n := CurrentScreen.Colors
	if len(arr) < n {
		Raise(5)
	}
	for i, v := range arr[:n] {
		PaletteRemap(i, int(math.RoundToEven(float64(v))))
	}
}

// PaletteReset restores the default palette (PALETTE without arguments).
func PaletteReset() {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	CurrentScreen.Palette = defaultPalette(CurrentScreen.Colors)
}

// egaToRGB converts a 6-bit EGA color number (0-63) to 8-bit RGB.
// The bits are rgbRGB: a capital letter adds 170 to its channel, a small one 85.
func egaToRGB(c int) (r, g, b uint8) {
	channel := func(shift int) uint8 { return uint8(c>>shift&1*170 + c>>(shift+3)&1*85) }
	return channel(2), channel(1), channel(0)
}

// IsGraphicsMode returns true when a graphics SCREEN mode is active and the
// Ebitengine window should handle keyboard input instead of the terminal.
func IsGraphicsMode() bool {
	return gfxActive.Load() || gfxTextMode.Load()
}

// IsTextMode returns true when SCREEN 0 is being rendered in the Ebitengine window.
func IsTextMode() bool {
	return gfxTextMode.Load()
}

// IsGraphicsWindowOpen returns true when the Ebitengine window has been created,
// regardless of whether we're in a graphics SCREEN mode or text mode (SCREEN 0).
// When the window exists, keyboard input goes to Ebitengine, so INPUT/LINE INPUT
// must read from the Ebitengine key buffer instead of stdin.
func IsGraphicsWindowOpen() bool {
	return gfxWindowCreated.Load()
}

// graphicsReadLine reads a full line from the Ebitengine key buffer (blocking).
// Used by INPUT/LINE INPUT when the graphics window is open and stdin is unavailable.
// Supports basic line editing: printable chars, backspace, enter. newline tells if
// Enter moves the cursor.
func graphicsReadLine(newline bool) string {
	var buf []byte
	col, low := Out.col, Out.row == Out.rows-1 && Out.last < Out.row
	var widths []int // columns of each character: a Tab has up to 8
	for {
		select {
		case k := <-gfxKeyBuf:
			if k == "\r" || k == "\n" {
				if newline {
					writeScreen("\n") // echo newline
				}
				seenScreen = screenSum()
				return string(buf)
			}
			if k == "\x08" || k == "\x7f" {
				// Backspace
				if len(buf) > 0 {
					n := len(buf) - 1                                         // WindowKey makes each character one byte
					if low && col-widths[n] < Out.width && col >= Out.width { // back to the row under the text window
						writeScreen(AnsiLocate(Out.rows, col-widths[n]+1) + strings.Repeat(" ", Out.width-col+widths[n]) + AnsiLocate(Out.rows, col-widths[n]+1))
					} else {
						writeScreen(strings.Repeat("\b \b", widths[n]))
					}
					col -= widths[n]
					buf, widths = buf[:n], widths[:n]
				}
				continue
			}
			// Skip special keys (two-byte scan codes starting with \x00 or \x1b)
			if len(k) > 0 && (k[0] == 0x00 || k[0] == 0x1b) {
				continue
			}
			// Printable character
			width := 1
			if k == "\t" {
				width = 8 - col%8
			}
			col += width
			buf, widths = append(buf, k...), append(widths, width)
			writeScreen(k) // echo
		}
	}
}

// InkeyFromGraphics reads a key from the Ebitengine key buffer (non-blocking).
// Returns "" if no key is available.
func InkeyFromGraphics() string {
	select {
	case k := <-gfxKeyBuf:
		seenScreen = screenSum()
		return k
	default:
		return ""
	}
}
