// graphics.go — Pixel graphics built-ins for the BASIC runtime.
//
// # Compiler Design Note: BASIC's Graphics Model
//
// Turbo BASIC ran on DOS-era PCs and had direct hardware access to the video
// card's framebuffer — a region of memory where each byte (or pair of bits)
// controlled one pixel on the screen. The SCREEN statement switched the video
// card into different display modes with different resolutions and colour depths.
//
// Common SCREEN modes and their hardware origins:
//
//	SCREEN 0  — Text mode (80x25 or 40x25); no pixel framebuffer.
//	SCREEN 1  — CGA 320x200, 4 colours; the classic early PC game mode.
//	SCREEN 2  — CGA 640x200, 2 colours (mono).
//	SCREEN 7  — EGA 320x200, 16 colours.
//	SCREEN 9  — EGA 640x350, 16 colours.
//	SCREEN 12 — VGA 640x480, 16 colours; common in later DOS programs.
//	SCREEN 13 — VGA/MCGA 320x200, 256 colours; beloved by DOS game developers.
//
// # Framebuffer Simulation
//
// Since we are running on modern hardware with no direct video memory access,
// this runtime simulates the framebuffer as a 2-D byte slice ([][]byte) where
// each element is a colour palette index. The palette maps indices to RGB values.
//
// This is the same approach used by emulators and DOS-compatibility layers: the
// in-memory framebuffer captures exactly what the program draws, and a separate
// rendering layer displays it: graphics_render.go turns the framebuffer into
// pixels, and the package runtime/window shows them.
//
// # Drawing Primitives
//
//   - PSET (x,y), c  — set one pixel.
//   - LINE (x1,y1)-(x2,y2), c  — draw a line using Bresenham's algorithm.
//   - LINE …, c, B   — draw a rectangle outline.
//   - LINE …, c, BF  — draw a filled rectangle.
//   - CIRCLE (x,y), r, c  — draw a circle or ellipse arc.
//   - PAINT (x,y), fill, border  — flood-fill using BFS.
//   - DRAW "cmdstring"  — execute GML (Graphics Macro Language) turtle commands.
//
// # GML (Graphics Macro Language) — the DRAW Command
//
// DRAW accepts a string of single-letter commands that move a virtual pen:
//
//	U n — up n pixels     D n — down     L n — left     R n — right
//	E n — diagonal up-right              F n — down-right
//	G n — down-left                      H n — up-left
//	M x,y — move/draw to absolute or relative coordinates
//	B — prefix: move without drawing (blank move)
//	N — prefix: draw but return pen to starting position
//	C n — set drawing colour index
//	S n — set scale factor (n/4: 4 = normal)
//	A n — set rotation (0-3 = 0°/90°/180°/270° counter-clockwise)
//	TA n — set rotation in degrees (-360 to 360)
//	P paint,border — flood-fill at the pen

package runtime

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"os"
	"os/signal"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Color represents an RGB color in the screen palette.
type Color struct {
	R, G, B uint8
}

// Screen represents the BASIC SCREEN mode state, including a virtual framebuffer.
type Screen struct {
	Mode        int
	Width       int
	Height      int
	Colors      int
	CursorX     int      // current graphics drawing position X
	CursorY     int      // current graphics drawing position Y
	Framebuffer [][]byte // [y][x] = palette index; nil for text mode 0
	Palette     []Color  // color palette for this mode
	// Graphics viewport (0,0,0,0 = full screen)
	ViewX1, ViewY1, ViewX2, ViewY2 int
	ViewportActive                 bool // true if viewport is set
	ViewRelative                   bool // VIEW without SCREEN: coordinates start at (ViewX1, ViewY1)
	// WINDOW: logical coordinates of the edges of the viewport
	WindowActive                         bool
	WinLeft, WinRight, WinTop, WinBottom float64
	// Last point in logical coordinates, more exact than CursorX/CursorY.
	// Used only with WINDOW, and only while lastExact is true.
	lastX, lastY float64
	lastExact    bool
	// Text scrolling viewport (0,0 = full screen)
	TextTop, TextBottom int
	// Draw GML state
	DrawColor byte // current draw color (set by Draw "Cn" and by COLOR)
	DrawScale int  // draw scale in quarters of a pixel (default 4)
	DrawAngle int  // draw angle in degrees, counter-clockwise
	FgColor   byte // foreground color set by COLOR statement (default 15 for screen modes)
	BgColor   byte // background color set by COLOR statement (default 0)
}

// defaultPalette returns the default color palette for the given number of colors.
// Palettes are based on standard CGA/EGA/VGA defaults.
func defaultPalette(nColors int) []Color {
	// Standard CGA 16-color palette (also used as base for EGA modes).
	cga16 := []Color{
		{0, 0, 0},       // 0  Black
		{0, 0, 170},     // 1  Blue
		{0, 170, 0},     // 2  Green
		{0, 170, 170},   // 3  Cyan
		{170, 0, 0},     // 4  Red
		{170, 0, 170},   // 5  Magenta
		{170, 85, 0},    // 6  Brown
		{170, 170, 170}, // 7  Light Gray
		{85, 85, 85},    // 8  Dark Gray
		{85, 85, 255},   // 9  Light Blue
		{85, 255, 85},   // 10 Light Green
		{85, 255, 255},  // 11 Light Cyan
		{255, 85, 85},   // 12 Light Red
		{255, 85, 255},  // 13 Light Magenta
		{255, 255, 85},  // 14 Yellow
		{255, 255, 255}, // 15 White
	}
	switch nColors {
	case 2:
		return []Color{cga16[0], cga16[15]}
	case 4:
		// SCREEN 1 (cyan/magenta/white on black), bright as on a VGA card.
		return []Color{
			{0, 0, 0},       // 0 Black
			{85, 255, 255},  // 1 Cyan
			{255, 85, 255},  // 2 Magenta
			{255, 255, 255}, // 3 White
		}
	case 16:
		return append([]Color(nil), cga16...)
	case 256:
		return append(append([]Color(nil), cga16...), vgaColors()...)
	}
	return append([]Color(nil), cga16...)
}

// vgaColors returns the default colors 16 to 255 of SCREEN 13: 16 grays, then the
// circle of 24 hues from blue over red and green in three brightnesses with three
// saturations each, then black.
func vgaColors() []Color {
	color := func(r, g, b int) Color { // each 0 to 63
		return Color{uint8(r * 255 / 63), uint8(g * 255 / 63), uint8(b * 255 / 63)}
	}
	var colors []Color
	for _, v := range []int{0, 5, 8, 11, 14, 17, 20, 24, 28, 32, 36, 40, 45, 50, 56, 63} {
		colors = append(colors, color(v, v, v))
	}
	// The five steps of a channel from its lowest to its highest value.
	for _, s := range [][5]int{
		{0, 16, 31, 47, 63}, {31, 39, 47, 55, 63}, {45, 49, 54, 58, 63},
		{0, 7, 14, 21, 28}, {14, 17, 21, 24, 28}, {20, 22, 24, 26, 28},
		{0, 4, 8, 12, 16}, {8, 10, 12, 14, 16}, {11, 12, 13, 15, 16},
	} {
		lo, hi := s[0], s[4]
		for i := range 24 {
			up, down := s[i%4], s[4-i%4]
			switch i / 4 {
			case 0: // blue to magenta
				colors = append(colors, color(up, lo, hi))
			case 1: // to red
				colors = append(colors, color(hi, lo, down))
			case 2: // to yellow
				colors = append(colors, color(hi, up, lo))
			case 3: // to green
				colors = append(colors, color(down, hi, lo))
			case 4: // to cyan
				colors = append(colors, color(lo, hi, up))
			case 5: // to blue
				colors = append(colors, color(lo, down, hi))
			}
		}
	}
	return append(colors, make([]Color, 8)...)
}

// allocFramebuffer allocates a Width×Height framebuffer filled with color index 0.
func allocFramebuffer(w, h int) [][]byte {
	fb := make([][]byte, h)
	for y := range fb {
		fb[y] = make([]byte, w)
	}
	return fb
}

// CurrentScreen holds the active screen mode. Default is text mode 0 (no framebuffer).
// Only the BASIC goroutine changes it; see gfxMu for the other goroutines.
var CurrentScreen = &Screen{Mode: 0, Width: 80, Height: 25, Colors: 16, DrawScale: 4}

// ignoreDrawing is true after SCREEN 3 or 4: drawing in the text mode does nothing then.
var ignoreDrawing bool

// needGraphics raises error 5 for a drawing statement in the text mode.
func needGraphics() {
	if CurrentScreen.Mode == 0 && !ignoreDrawing {
		Raise(5)
	}
}

// ScreenMode activates the given BASIC SCREEN mode.
//
// Each mode specifies a pixel width, height, and colour depth. The function
// allocates a fresh framebuffer for graphic modes (mode != 0) and sets the
// default colour palette. An unknown mode number is error 5. The modes 3
// (Hercules) and 4 exist in Turbo BASIC but not here: they change nothing.
//
// SCREEN 0 is special: it is text mode with no framebuffer. Drawing in it is error 5.
func ScreenMode(mode int) {
	type modeSpec struct{ w, h, c int }
	specs := map[int]modeSpec{
		0:  {80, 25, 16},    // Text mode — no framebuffer
		1:  {320, 200, 4},   // CGA
		2:  {640, 200, 2},   // CGA mono
		7:  {320, 200, 16},  // EGA
		8:  {640, 200, 16},  // EGA
		9:  {640, 350, 16},  // EGA
		10: {640, 350, 4},   // EGA mono
		11: {640, 480, 2},   // VGA mono
		12: {640, 480, 16},  // VGA
		13: {320, 200, 256}, // MCGA/VGA 256
	}
	spec, ok := specs[mode]
	if !ok {
		if mode != 3 && mode != 4 {
			Raise(5)
		}
		ignoreDrawing = true
		return
	}
	ignoreDrawing = false
	syncText() // the text before belongs to the old screen
	resetTextWindow()
	resetTextColors()
	ShowCursor(1)
	Out.setScreen(spec.w / 8)
	if mode == 0 {
		Out.setScreen(screenWidth)
	}
	s := &Screen{
		Mode:      mode,
		Width:     spec.w,
		Height:    spec.h,
		Colors:    spec.c,
		Palette:   defaultPalette(spec.c),
		DrawColor: byte(min(spec.c-1, 15)),
		DrawScale: 4,
		FgColor:   byte(min(spec.c-1, 15)), // white
		BgColor:   0,
	}
	if mode != 0 {
		s.Framebuffer = allocFramebuffer(spec.w, spec.h)
		s.centreLastPoint()
	}

	if mode == 0 && gfxWindowCreated.Load() {
		// Switching to text mode while the Ebitengine window is open:
		// render text in the window instead of closing it.
		setCurrentScreen(s)
		Out.last, Out.rows = s.textRows()-2, s.textRows()
		gfxTextMode.Store(true)
		gfxActive.Store(true)
		// Resize the window to 640x400 (80 cols × 8px, 25 rows × 16px).
		requestResize(640, 400, 0)
		// Reset the text buffer for the fresh SCREEN 0.
		if tb := TextBuf.Load(); tb != nil {
			tb.SetColor(7, 0)
			tb.Clear()
		}
		// Ensure the text writer is installed (intercepts stdout).
		InstallTextWriter()
		return
	}

	if mode != 0 && gfxTextMode.Load() {
		// Switching from text mode to a graphics mode.
		gfxTextMode.Store(false)
	}

	// Close any existing graphics window before switching modes.
	CloseGraphicsWindow()
	setCurrentScreen(s)
	Out.last, Out.rows = s.textRows()-2, s.textRows()
	// Open a graphics window for non-text modes.
	if mode != 0 {
		OpenGraphicsWindow()
		// Install text writer so PRINT/INPUT text renders into the framebuffer
		// via the Ebitengine window instead of going to the terminal.
		textCols := spec.w / 8
		InstallTextWriterWithSize(textCols, s.textRows())
		TextBuf.Load().SetColor(s.FgColor, 0)
	}
}

// textRows returns the number of text rows on the screen.
func (s *Screen) textRows() int {
	if s.Height == 480 {
		return 30 // SCREEN 11 and 12
	}
	return screenRows
}

// setCurrentScreen replaces CurrentScreen.
func setCurrentScreen(s *Screen) {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	CurrentScreen = s
}

// ClearScreen fills the framebuffer with color index 0 (background).
func ClearScreen() {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	clearFramebuffer()
}

// clearFramebuffer is ClearScreen for a caller that holds gfxMu.
func clearFramebuffer() {
	if CurrentScreen.Framebuffer == nil {
		return
	}
	for y := range CurrentScreen.Framebuffer {
		for x := range CurrentScreen.Framebuffer[y] {
			CurrentScreen.Framebuffer[y][x] = 0
		}
	}
}

// clearRows fills the pixel rows y1 to y2-1 with color index 0. It locks gfxMu.
func clearRows(y1, y2 int) {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	for y := y1; y < y2; y++ {
		clear(CurrentScreen.Framebuffer[y])
	}
}

// clearViewport fills the graphics viewport, or the whole screen when there is
// none, with color index 0. It locks gfxMu.
func clearViewport() {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	s := CurrentScreen
	if !s.ViewportActive {
		clearFramebuffer()
		return
	}
	for y := s.ViewY1; y <= s.ViewY2; y++ {
		for x := s.ViewX1; x <= s.ViewX2; x++ {
			pset(x, y, 0)
		}
	}
}

// centreLastPoint moves the last point to the centre of the viewport, or of the
// screen when there is none.
func (s *Screen) centreLastPoint() {
	s.CursorX, s.CursorY = s.Width/2, s.Height/2
	if s.ViewportActive {
		s.CursorX, s.CursorY = s.ViewX1+(s.ViewX2-s.ViewX1)/2+1, s.ViewY1+(s.ViewY2-s.ViewY1)/2+1
	}
	s.lastExact = false
}

// colorIndex converts the color argument of a drawing statement to a palette
// index. A color above the highest one of the mode becomes the highest one.
func colorIndex(v float64) byte {
	c := toInteger(v)
	if c < 0 || c > 255 {
		Raise(5)
	}
	return byte(min(c, CurrentScreen.Colors-1))
}

// useColor is colorIndex for a statement that also sets the color of DRAW.
func useColor(v float64) byte {
	CurrentScreen.DrawColor = colorIndex(v)
	return CurrentScreen.DrawColor
}

// toInteger rounds v as BASIC does (see Cint). Outside the range of an INTEGER it
// is error 6.
func toInteger(v float64) int {
	v = math.RoundToEven(v)
	if !(v >= math.MinInt16 && v <= math.MaxInt16) {
		Raise(6)
	}
	return int(v)
}

// pset is an internal helper that sets a pixel with bounds and viewport checking.
// The caller holds gfxMu.
func pset(x, y int, color byte) {
	s := CurrentScreen
	fb := s.Framebuffer
	if fb == nil {
		return
	}
	// Viewport clipping
	if s.ViewportActive {
		if x < s.ViewX1 || x > s.ViewX2 || y < s.ViewY1 || y > s.ViewY2 {
			return
		}
	}
	// Framebuffer bounds check
	if y < 0 || y >= len(fb) {
		return
	}
	if x < 0 || x >= len(fb[y]) {
		return
	}
	fb[y][x] = color
}

// bresenhamLine draws a straight line from (x0,y0) to (x1,y1) using Bresenham's
// integer line algorithm.
//
// Bresenham's algorithm (1965) draws lines using only integer addition and
// comparison — no floating-point arithmetic required. It maintains an error
// accumulator that tracks how far the actual line has deviated from the ideal
// mathematical line, and steps the minor axis whenever the error exceeds 0.5
// of a pixel. This made it extremely fast on the integer-only hardware of the
// 1980s and it is still the standard algorithm for rasterising lines.
func bresenhamLine(x0, y0, x1, y1 int, color byte) {
	styledLine(x0, y0, x1, y1, color, 0xFFFF)
}

// styledLine is bresenhamLine with a pattern: the highest bit of style belongs
// to the first pixel, and a 0 bit leaves the pixel as it is. It returns the
// pattern for the pixel after the line. As in BASIC, the line runs from top to
// bottom, and a horizontal one from the second point to the first.
func styledLine(x0, y0, x1, y1 int, color byte, style uint16) uint16 {
	if y1 <= y0 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	sx := 1
	if x0 > x1 {
		sx = -1
	}
	sy := 1
	if y0 > y1 {
		sy = -1
	}
	// Each step moves one pixel on the longer axis. Only the steps on the screen
	// count: the window waits for gfxMu, and a line can be very long.
	left, top, right, bottom := CurrentScreen.visible()
	steps, first, last := dx, 0, 0
	if dx >= dy {
		first, last = stepsInside(x0, sx, left, right)
	} else {
		steps = dy
		first, last = stepsInside(y0, sy, top, bottom)
	}
	next := bits.RotateLeft16(style, (steps+1)%16)
	last = min(last, steps)
	if first > last {
		return next
	}
	err := dx - dy
	if first > 0 {
		// The other axis has made round(first * shorter / longer) steps by now.
		hi, lo := bits.Mul64(2*uint64(first), uint64(min(dx, dy)))
		lo, carry := bits.Add64(lo, uint64(steps-1), 0)
		q, _ := bits.Div64(hi+carry, lo, 2*uint64(steps))
		nx, ny := first, int(q)
		if dx < dy {
			nx, ny = ny, nx
		}
		x0 += sx * nx
		y0 += sy * ny
		err += ny*dx - nx*dy
		style = bits.RotateLeft16(style, first%16)
	}
	for step := first; ; step++ {
		if style&0x8000 != 0 {
			pset(x0, y0, color)
		}
		style = bits.RotateLeft16(style, 1)
		if step == last {
			return next
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += sx
		}
		if e2 < dx {
			err += dx
			y0 += sy
		}
	}
}

// visible returns the corners of the area that drawing can change: the viewport or
// the screen. It is empty if there is no framebuffer.
func (s *Screen) visible() (left, top, right, bottom int) {
	if s.Framebuffer == nil {
		return 0, 0, -1, -1
	}
	if s.ViewportActive {
		return s.ViewX1, s.ViewY1, s.ViewX2, s.ViewY2
	}
	return 0, 0, s.Width - 1, s.Height - 1
}

// stepsInside returns the first and the last step, counted from 0, that is from
// low to high if step 0 is at start and each step adds dir, 1 or -1.
func stepsInside(start, dir, low, high int) (first, last int) {
	if dir < 0 {
		return max(start-high, 0), start - low
	}
	return max(low-start, 0), high - start
}

// Pset sets a pixel at (x, y) to the given color index.
func Pset(x, y, color float64) {
	needGraphics()
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	ix, iy := toScreen(x, y)
	pset(ix, iy, useColor(color))
	setLastPoint(x, y)
}

// Point returns the color palette index of the pixel at coordinates (x, y).
// Returns -1 outside the screen or the viewport, and 0 if there is no framebuffer.
func Point(x, y float64) float64 {
	needGraphics()
	gfxMu.Lock()
	defer gfxMu.Unlock()
	s := CurrentScreen
	fb := s.Framebuffer
	if fb == nil {
		return 0
	}
	ix, iy := toScreen(x, y)
	if iy < 0 || iy >= len(fb) || ix < 0 || ix >= len(fb[iy]) {
		return -1
	}
	if s.ViewportActive && (ix < s.ViewX1 || ix > s.ViewX2 || iy < s.ViewY1 || iy > s.ViewY2) {
		return -1
	}
	return float64(fb[iy][ix])
}

// PointInfo implements POINT(n), which returns a coordinate of the last point.
// n = 0: physical x, 1: physical y, 2: logical x, 3: logical y. The logical
// coordinates are those of WINDOW; without WINDOW they equal the physical ones.
func PointInfo(n int) float64 {
	s := CurrentScreen
	px, py := s.CursorX, s.CursorY
	if s.ViewRelative {
		px -= s.ViewX1
		py -= s.ViewY1
	}
	switch n {
	case 0:
		return float64(px)
	case 1:
		return float64(py)
	case 2:
		return LastX()
	case 3:
		return LastY()
	}
	Raise(5)
	return 0
}

// SetGraphicsColor sets the foreground and background color for graphics mode.
// Called by the COLOR statement when in a SCREEN mode.
func SetGraphicsColor(fg, bg int) {
	s := CurrentScreen
	if fg >= 0 && fg < s.Colors {
		s.FgColor = byte(fg)
		s.DrawColor = byte(fg)
	}
	if bg >= 0 && bg < s.Colors {
		s.BgColor = byte(bg)
	}
}

// setCGAColors is COLOR background, palette of SCREEN 1. The drawing color stays
// 3. An even palette has green, red and brown, an odd one cyan, magenta and white.
func setCGAColors(background, palette int) {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	s, colors := CurrentScreen, defaultPalette(16)
	if background >= 0 {
		s.Palette[0] = colors[background%16]
	}
	if palette >= 0 {
		for i := 1; i < 4; i++ {
			s.Palette[i] = colors[8+2*i+palette%2]
		}
	}
}

// GetForegroundColor returns the current foreground color index (for use as
// the default drawing color when PSET/LINE/CIRCLE omit the color argument).
func GetForegroundColor() float64 {
	return float64(CurrentScreen.FgColor)
}

// GetBackgroundColor returns the current background color index (used by PRESET).
func GetBackgroundColor() float64 {
	return float64(CurrentScreen.BgColor)
}

// DrawLine draws a line or box. boxMode is "", "B", or "BF".
// Named DrawLine to avoid conflict with Go's bufio.Scanner line reading.
// style is the optional 16-bit pattern of a line or box, see styledLine. The
// pattern goes on from one side of a box to the next. BF ignores it.
func DrawLine(x1, y1, x2, y2, color float64, boxMode string, style ...int) {
	needGraphics()
	pattern := uint16(0xFFFF)
	if len(style) > 0 {
		pattern = uint16(style[0])
	}
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	ix1, iy1 := toScreen(x1, y1)
	ix2, iy2 := toScreen(x2, y2)
	c := useColor(color)
	setLastPoint(x2, y2)

	switch boxMode {
	case "":
		// Bresenham line
		styledLine(ix1, iy1, ix2, iy2, c, pattern)

	case "B":
		// Rectangle outline: draw 4 sides
		pattern = styledLine(ix1, iy2, ix2, iy2, c, pattern)
		pattern = styledLine(ix1, iy1, ix2, iy1, c, pattern)
		pattern = styledLine(ix2, iy1, ix2, iy2, c, pattern)
		styledLine(ix1, iy1, ix1, iy2, c, pattern)

	case "BF":
		// Filled rectangle
		// Ensure correct ordering
		startY, endY := iy1, iy2
		if startY > endY {
			startY, endY = endY, startY
		}
		startX, endX := ix1, ix2
		if startX > endX {
			startX, endX = endX, startX
		}
		// The window waits for gfxMu: do not walk over a huge area off the screen.
		startX, endX = max(startX, 0), min(endX, CurrentScreen.Width-1)
		startY, endY = max(startY, 0), min(endY, CurrentScreen.Height-1)
		for row := startY; row <= endY; row++ {
			for col := startX; col <= endX; col++ {
				pset(col, row, c)
			}
		}
	}
}

// DrawLineStep is DrawLine for LINE (x1,y1)-STEP(dx,dy): the second point is relative
// to the first. Without WINDOW both are in whole pixels.
func DrawLineStep(x1, y1, dx, dy, color float64, boxMode string, style ...int) {
	if !CurrentScreen.WindowActive {
		x1, y1 = math.RoundToEven(x1), math.RoundToEven(y1)
	}
	DrawLine(x1, y1, x1+stepDistance(dx), y1+stepDistance(dy), color, boxMode, style...)
}

// Circle draws an ellipse or arc.
// aspect: 1.0 = circle, <1 = wide ellipse, >1 = tall ellipse. The radius is the
// longer one: the x radius up to an aspect of 1, the y radius above. The generated code
// passes DefaultAspect when the program gives no aspect.
// start/end are in radians, counter-clockwise; 0,0 means full circle. A negative
// start or end stands for its absolute value plus a line from the centre to
// that end of the arc.
func Circle(x, y, radius, color, start, end, aspect float64) {
	needGraphics()
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	cx, cy := toScreen(x, y)
	c := colorIndex(color)
	if s := CurrentScreen; s.WindowActive {
		// The radius is measured along the x axis.
		_, _, w, _ := s.viewArea()
		radius *= w / (s.WinRight - s.WinLeft)
	}
	if toInteger(radius) < 0 || radius < 0 || math.Abs(start) > maxAngle || math.Abs(end) > maxAngle {
		Raise(5)
	}
	setLastPoint(x, y)
	CurrentScreen.DrawColor = c

	rx := radius
	ry := radius * aspect
	if aspect > 1 {
		rx, ry = radius/aspect, radius
	}
	rx, ry = math.RoundToEven(rx), math.RoundToEven(ry)

	if start == 0 && end == 0 {
		// Full ellipse using midpoint algorithm
		// We'll use a parametric approach for generality with aspect ratio
		// For integer radius, use midpoint circle; for aspect != 1 use parametric
		if aspect == 1.0 {
			// Midpoint circle algorithm
			r := int(rx)
			ddx := 0
			ddy := r
			d := 1 - r
			plotCirclePoints(cx, cy, ddx, ddy, c)
			for ddx < ddy {
				if d < 0 {
					d += 2*ddx + 3
				} else {
					d += 2*(ddx-ddy) + 5
					ddy--
				}
				ddx++
				plotCirclePoints(cx, cy, ddx, ddy, c)
			}
		} else {
			// Parametric ellipse
			steps := int(2 * math.Pi * math.Max(rx, ry))
			if steps < 1 {
				steps = 1
			}
			var lastX, lastY int
			for i := 0; i <= steps; i++ {
				angle := 2 * math.Pi * float64(i) / float64(steps)
				px := cx + int(math.Round(rx*math.Cos(angle)))
				py := cy + int(math.Round(ry*math.Sin(angle)))
				if i == 0 {
					lastX, lastY = px, py
				}
				// A line and not a point: PAINT must find no gap.
				bresenhamLine(lastX, lastY, px, py, c)
				lastX, lastY = px, py
			}
		}
	} else {
		// Arc: step from start to end
		// Angles run counter-clockwise, but the y axis of the screen points down.
		arcPoint := func(angle float64) (int, int) {
			return cx + int(math.Round(rx*math.Cos(angle))), cy - int(math.Round(ry*math.Sin(angle)))
		}
		startAngle := math.Abs(start)
		endAngle := math.Abs(end)
		if endAngle < startAngle {
			endAngle += 2 * math.Pi
		}
		step := 1.0 / math.Max(rx, ry)
		if step <= 0 {
			step = 0.01
		}
		// A step moves at most one pixel in x and in y, so there are no gaps.
		for angle := startAngle; angle <= endAngle; angle += step {
			px, py := arcPoint(angle)
			pset(px, py, c)
		}
		// Make sure endpoint is drawn
		px, py := arcPoint(endAngle)
		pset(px, py, c)
		if start < 0 {
			px, py := arcPoint(startAngle)
			bresenhamLine(cx, cy, px, py, c)
		}
		if end < 0 {
			bresenhamLine(cx, cy, px, py, c)
		}
	}
}

// maxAngle is 2*pi with a margin for a program that calculates in SINGLE.
const maxAngle = 2*math.Pi + 1e-5

// plotCirclePoints plots all 8 symmetric points of a circle.
func plotCirclePoints(cx, cy, x, y int, color byte) {
	pset(cx+x, cy+y, color)
	pset(cx-x, cy+y, color)
	pset(cx+x, cy-y, color)
	pset(cx-x, cy-y, color)
	pset(cx+y, cy+x, color)
	pset(cx-y, cy+x, color)
	pset(cx+y, cy-x, color)
	pset(cx-y, cy-x, color)
}

// Paint flood-fills the area reachable from (x,y) with fillColor, stopping at
// pixels that already have borderColor.
//
// BASIC: PAINT (x,y), fillColor, borderColor
//
// Only the neighbours above, below, left and right count, not the diagonal ones.
// See floodFill.
func Paint(x, y, fillColor, borderColor float64) {
	needGraphics()
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	if CurrentScreen.Framebuffer == nil {
		return
	}
	fill, border := colorIndex(fillColor), colorIndex(borderColor)
	setLastPoint(x, y)
	CurrentScreen.DrawColor = fill
	floodFill(CurrentScreen.CursorX, CurrentScreen.CursorY, fill, border)
}

// PaintFill is Paint without a border color: the fill color is the border too.
func PaintFill(x, y, fillColor float64) { Paint(x, y, fillColor, fillColor) }

// floodFill is Paint for a framebuffer position. The caller holds gfxMu.
func floodFill(startX, startY int, fc, bc byte) {
	s := CurrentScreen
	fb := s.Framebuffer

	// Bounds check start position
	if startY < 0 || startY >= len(fb) || startX < 0 || startX >= len(fb[startY]) {
		return
	}
	if s.ViewportActive && (startX < s.ViewX1 || startX > s.ViewX2 || startY < s.ViewY1 || startY > s.ViewY2) {
		return
	}

	left, right := 0, len(fb[startY])-1
	top, bottom := 0, len(fb)-1
	if s.ViewportActive {
		left, right = max(left, s.ViewX1), min(right, s.ViewX2)
		top, bottom = max(top, s.ViewY1), min(bottom, s.ViewY2)
	}

	// As in BASIC, only the border color ends a piece of a row. The fill goes on
	// through pixels that have the fill color already, but not from a piece
	// that has no other pixels.
	type point struct{ x, y int }
	todo := []point{{startX, startY}}
	for len(todo) > 0 {
		p := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		row := fb[p.y]
		if row[p.x] == bc {
			continue
		}
		x1, x2, changed := p.x, p.x, false
		for x1 > left && row[x1-1] != bc {
			x1--
		}
		for x2 < right && row[x2+1] != bc {
			x2++
		}
		for x := x1; x <= x2; x++ {
			changed = changed || row[x] != fc
			row[x] = fc
		}
		if !changed {
			continue
		}
		for _, y := range [2]int{p.y - 1, p.y + 1} {
			if y < top || y > bottom {
				continue
			}
			for x := x1; x <= x2; x++ {
				if fb[y][x] != bc && (x == x1 || fb[y][x-1] == bc) {
					todo = append(todo, point{x, y})
				}
			}
		}
	}
}

// DefaultAspect is the aspect of CIRCLE if the program gives none: a circle looks
// round on a screen with the shape 4:3.
func DefaultAspect() float64 {
	return float64(CurrentScreen.Height*4) / float64(CurrentScreen.Width*3)
}

// rotateDirection turns a vector counter-clockwise by an angle in degrees, so that
// it keeps its length on a screen with the shape 4:3. The y axis of the screen
// points down.
func rotateDirection(dx, dy, angle int) (int, int) {
	x, y, aspect := float64(dx), float64(dy), DefaultAspect()
	switch angle {
	case 0, 360:
		return dx, dy
	case 90:
		return int(y / aspect), -int(math.Floor(x * aspect))
	case 180:
		return -dx, -dy
	case 270:
		return -int(y / aspect), int(math.Floor(x * aspect))
	}
	sin, cos := math.Sincos(float64(angle) * math.Pi / 180)
	return int(math.RoundToEven(x*cos + y*sin/aspect)), int(math.RoundToEven(y*cos - x*sin*aspect))
}

// drawMoves has the direction of the DRAW commands that move by a number of steps.
var drawMoves = map[byte][2]int{
	'U': {0, -1}, 'D': {0, 1}, 'L': {-1, 0}, 'R': {1, 0},
	'E': {1, -1}, 'F': {1, 1}, 'G': {-1, 1}, 'H': {-1, -1},
}

// Draw executes a GML (Graphics Macro Language) command string. An unknown command
// or a wrong number is error 5; the commands before it have been executed.
func Draw(cmd string) {
	needGraphics()
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	s := CurrentScreen
	if s.Framebuffer == nil {
		return
	}
	s.lastExact = false // the pen moves in screen pixels

	rest := strings.ToUpper(strings.ReplaceAll(cmd, " ", "")) // blanks have no meaning
	accept := func(text string) bool {
		var ok bool
		rest, ok = strings.CutPrefix(rest, text)
		return ok
	}
	// number reads a number from low to high.
	number := func(low, high int) int {
		n := 0
		if n < len(rest) && (rest[n] == '+' || rest[n] == '-') {
			n++
		}
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		v, err := strconv.Atoi(rest[:n])
		if err != nil || v < low || v > high {
			Raise(5)
		}
		rest = rest[n:]
		return v
	}
	// B moves without drawing and N comes back after drawing. Both are for the
	// next move, also when other commands are in between.
	noDraw, noMove := false, false
	move := func(x, y int) {
		if !noDraw {
			bresenhamLine(s.CursorX, s.CursorY, x, y, s.DrawColor)
		}
		if !noMove {
			s.CursorX, s.CursorY = x, y
		}
		noDraw, noMove = false, false
	}
	const most = 9999 // steps or coordinate

	for rest != "" {
		ch := rest[0]
		rest = rest[1:]
		switch ch {
		case ';':
		case 'B':
			noDraw = true
		case 'N':
			noMove = true
		case 'C':
			s.DrawColor = colorIndex(float64(number(0, 255)))
		case 'S':
			s.DrawScale = number(1, 255)
		case 'A':
			s.DrawAngle = number(0, 3) * 90
		case 'T':
			if !accept("A") {
				Raise(5)
			}
			s.DrawAngle = number(-360, 360)
		case 'P':
			fill := number(0, 255)
			if !accept(",") {
				Raise(5)
			}
			border := number(0, 255)
			floodFill(s.CursorX, s.CursorY, useColor(float64(fill)), colorIndex(float64(border)))
		case 'M':
			// With a sign, x and y are relative to the pen.
			relative := strings.HasPrefix(rest, "+") || strings.HasPrefix(rest, "-")
			x := number(-most, most)
			if !accept(",") {
				Raise(5)
			}
			y := number(-most, most)
			switch {
			case relative:
				dx, dy := rotateDirection(x*s.DrawScale/4, y*s.DrawScale/4, s.DrawAngle)
				x, y = s.CursorX+dx, s.CursorY+dy
			case s.ViewRelative:
				x, y = x+s.ViewX1, y+s.ViewY1
			}
			move(x, y)
		default:
			direction, ok := drawMoves[ch]
			if !ok {
				Raise(5)
			}
			steps := 1
			if rest != "" && strings.IndexByte("+-0123456789", rest[0]) >= 0 {
				steps = number(-most, most)
			}
			steps = steps * s.DrawScale / 4
			dx, dy := rotateDirection(direction[0]*steps, direction[1]*steps, s.DrawAngle)
			move(s.CursorX+dx, s.CursorY+dy)
		}
	}
}

// ViewPort sets the graphics viewport (VIEW). Later coordinates are relative to
// its upper left corner.
// fillColor >= 0: fill the viewport area with that color.
// borderColor >= 0: draw a border around the viewport, one pixel outside it.
func ViewPort(x1, y1, x2, y2, fillColor, borderColor float64) {
	needGraphics()
	setViewPort(x1, y1, x2, y2, fillColor, borderColor, true)
}

// ViewPortScreen is ViewPort for VIEW SCREEN: later coordinates stay relative
// to the screen, and the viewport only clips.
func ViewPortScreen(x1, y1, x2, y2, fillColor, borderColor float64) {
	needGraphics()
	setViewPort(x1, y1, x2, y2, fillColor, borderColor, false)
}

func setViewPort(x1, y1, x2, y2, fillColor, borderColor float64, relative bool) {
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	s := CurrentScreen
	// The corners are pixels, not logical coordinates of WINDOW.
	ix1, ix2 := roundCoord(math.Min(x1, x2)), roundCoord(math.Max(x1, x2))
	iy1, iy2 := roundCoord(math.Min(y1, y2)), roundCoord(math.Max(y1, y2))
	if ix1 == ix2 || iy1 == iy2 || s.Framebuffer != nil && (ix1 < 0 || iy1 < 0 || ix2 >= s.Width || iy2 >= s.Height) {
		Raise(5)
	}
	var fc, bc byte
	if fillColor >= 0 {
		fc = colorIndex(fillColor)
	}
	if borderColor >= 0 {
		bc = colorIndex(borderColor)
	}
	ViewReset() // the border is not clipped

	if fillColor >= 0 {
		s.DrawColor = fc
		for row := iy1; row <= iy2; row++ {
			for col := ix1; col <= ix2; col++ {
				pset(col, row, fc)
			}
		}
	}

	if borderColor >= 0 {
		s.DrawColor = bc
		bresenhamLine(ix1-1, iy1-1, ix2+1, iy1-1, bc) // top
		bresenhamLine(ix2+1, iy1-1, ix2+1, iy2+1, bc) // right
		bresenhamLine(ix2+1, iy2+1, ix1-1, iy2+1, bc) // bottom
		bresenhamLine(ix1-1, iy2+1, ix1-1, iy1-1, bc) // left
	}

	s.ViewX1, s.ViewY1, s.ViewX2, s.ViewY2 = ix1, iy1, ix2, iy2
	s.ViewportActive = true
	s.ViewRelative = relative
	s.centreLastPoint()
}

// ViewReset removes the graphics viewport (VIEW without arguments).
func ViewReset() {
	s := CurrentScreen
	s.ViewportActive = false
	s.ViewRelative = false
	s.centreLastPoint()
}

// SetWindow maps logical coordinates to the viewport (WINDOW). The smaller x is
// at the left. The larger y is at the top, or at the bottom when screen is true
// (WINDOW SCREEN). An area without width or height is error 5.
func SetWindow(x1, y1, x2, y2 float64, screen bool) {
	needGraphics()
	if x1 == x2 || y1 == y2 {
		Raise(5)
	}
	s := CurrentScreen
	s.WindowActive = true
	s.lastExact = false
	s.WinLeft, s.WinRight = math.Min(x1, x2), math.Max(x1, x2)
	s.WinTop, s.WinBottom = math.Max(y1, y2), math.Min(y1, y2)
	if screen {
		s.WinTop, s.WinBottom = s.WinBottom, s.WinTop
	}
}

// WindowReset switches the logical coordinates off (WINDOW without arguments).
func WindowReset() {
	CurrentScreen.WindowActive = false
	CurrentScreen.lastExact = false
}

// roundCoord rounds a coordinate to a pixel as BASIC does (see Cint).
func roundCoord(v float64) int { return clampCoord(math.RoundToEven(v)) }

// clampCoord converts v to an int. It limits a value so large that the calculation
// with coordinates could overflow.
func clampCoord(v float64) int {
	const limit = math.MaxInt / 16
	switch {
	case v >= limit:
		return limit
	case v > -limit:
		return int(v)
	}
	return -limit
}

// viewArea returns the upper left corner of the viewport in physical
// coordinates, and the distances to its right and bottom edges (at least 1).
// Physical coordinates are pixels as used without WINDOW: relative to the
// viewport after VIEW, relative to the screen after VIEW SCREEN.
func (s *Screen) viewArea() (x0, y0, w, h float64) {
	if !s.ViewportActive {
		return 0, 0, math.Max(float64(s.Width-1), 1), math.Max(float64(s.Height-1), 1)
	}
	if !s.ViewRelative {
		x0, y0 = float64(s.ViewX1), float64(s.ViewY1)
	}
	return x0, y0, math.Max(float64(s.ViewX2-s.ViewX1), 1), math.Max(float64(s.ViewY2-s.ViewY1), 1)
}

// toPhysical converts logical coordinates to physical pixels, not rounded.
func (s *Screen) toPhysical(x, y float64) (float64, float64) {
	if !s.WindowActive {
		return x, y
	}
	x0, y0, w, h := s.viewArea()
	return x0 + (x-s.WinLeft)*w/(s.WinRight-s.WinLeft), y0 + (y-s.WinTop)*h/(s.WinBottom-s.WinTop)
}

// toLogical is the inverse of toPhysical.
func (s *Screen) toLogical(px, py float64) (float64, float64) {
	if !s.WindowActive {
		return px, py
	}
	x0, y0, w, h := s.viewArea()
	return s.WinLeft + (px-x0)*(s.WinRight-s.WinLeft)/w, s.WinTop + (py-y0)*(s.WinBottom-s.WinTop)/h
}

// toScreen converts the coordinates of a drawing statement to a framebuffer
// position: WINDOW mapping, rounding, then the origin of the viewport.
func toScreen(x, y float64) (int, int) {
	s := CurrentScreen
	px, py := s.toPhysical(x, y)
	ix, iy := toInteger(px), toInteger(py)
	if s.ViewRelative {
		ix += s.ViewX1
		iy += s.ViewY1
	}
	return ix, iy
}

// setLastPoint makes (x, y) the point that STEP and LINE -(x,y) start from.
func setLastPoint(x, y float64) {
	s := CurrentScreen
	s.CursorX, s.CursorY = toScreen(x, y)
	s.lastX, s.lastY = x, y
	s.lastExact = true
}

// lastPoint returns the last point in the coordinates of drawing statements.
func lastPoint() (float64, float64) {
	s := CurrentScreen
	if s.WindowActive && s.lastExact {
		return s.lastX, s.lastY
	}
	px, py := s.CursorX, s.CursorY
	if s.ViewRelative {
		px -= s.ViewX1
		py -= s.ViewY1
	}
	return s.toLogical(float64(px), float64(py))
}

// StepX returns the x coordinate of a point STEP(x, y). Without WINDOW the distance
// is in whole pixels.
func StepX(x float64) float64 { return LastX() + stepDistance(x) }

// StepY returns the y coordinate of a point STEP(x, y).
func StepY(y float64) float64 { return LastY() + stepDistance(y) }

func stepDistance(v float64) float64 {
	if CurrentScreen.WindowActive {
		return v
	}
	return math.RoundToEven(v)
}

// LastX returns the x coordinate of the last point referenced.
func LastX() float64 {
	x, _ := lastPoint()
	return x
}

// LastY returns the y coordinate of the last point referenced.
func LastY() float64 {
	_, y := lastPoint()
	return y
}

// Pmap converts one coordinate between logical (WINDOW) and physical (pixel)
// coordinates. n = 0: logical x to physical, 1: logical y to physical,
// 2: physical x to logical, 3: physical y to logical.
func Pmap(v float64, n int) float64 {
	s := CurrentScreen
	switch n {
	case 0:
		x, _ := s.toPhysical(v, 0)
		return math.RoundToEven(x)
	case 1:
		_, y := s.toPhysical(0, v)
		return math.RoundToEven(y)
	case 2:
		x, _ := s.toLogical(v, 0)
		return x
	case 3:
		_, y := s.toLogical(0, v)
		return y
	}
	Raise(5)
	return 0
}

// maxTextRow returns the last row that LOCATE and VIEW PRINT accept: the most
// rows that WIDTH can select in the current mode, because WIDTH does nothing here.
func maxTextRow() int {
	switch CurrentScreen.Mode {
	case 0:
		return 50
	case 9, 10:
		return 43
	case 11, 12:
		return 60
	}
	return 25
}

// ViewPrint sets the text scrolling viewport (top/bottom row numbers). In the
// window it also moves the cursor to the first row of it.
func ViewPrint(top, bottom float64) {
	if int(top) < 1 || int(bottom) < int(top) || int(bottom) > maxTextRow() {
		Raise(5)
	}
	CurrentScreen.TextTop = int(top)
	CurrentScreen.TextBottom = int(bottom)
	setTextWindow(int(top), int(bottom))
}

// setTextWindow makes the rows top to bottom of the window or the terminal scroll, and
// moves the cursor to the first one.
func setTextWindow(top, bottom int) {
	syncText()
	if IsTextWriterActive() || isTerminal(os.Stdout) {
		if terminalRows = !IsTextWriterActive(); terminalRows {
			catchInterrupt()
		}
		region := fmt.Sprintf("\033[%d;%dr", top, bottom)
		if oneRow = terminalRows && top == bottom; oneRow {
			// Enter in INPUT must not scroll other rows. Below the region it never scrolls.
			region = "\033[r"
			if top > 2 {
				region = fmt.Sprintf("\033[1;%dr", top-1)
			}
		}
		writeScreen(region + AnsiLocate(top, 1))
	}
	Out.row, Out.col, Out.wrap = top-1, 0, false
	Out.last = min(bottom, CurrentScreen.textRows()) - 1
}

// terminalRows is true after VIEW PRINT or limitTerminal has limited the scrolling of
// the terminal.
var terminalRows bool

// oneRow is true after VIEW PRINT with a single row in a terminal, which cannot scroll
// one row: Printer.send clears it instead.
var oneRow bool

// limitTerminal makes a terminal with more rows than the BASIC screen scroll as that
// screen: in all rows but the last. CLS and LOCATE call it; before them the program
// writes to the terminal as any other command.
func limitTerminal() {
	if !terminalRows && !IsTextWriterActive() && isTerminal(os.Stdout) {
		terminalRows = true
		catchInterrupt()
		writeScreen(fmt.Sprintf("\0337\033[1;%dr\0338", CurrentScreen.textRows()-1))
	}
}

// cursorHidden is true after LOCATE has hidden the cursor of the terminal.
var cursorHidden bool

// ShowCursor implements the third argument of LOCATE, 0 or 1. The window has no cursor.
func ShowCursor(n int) {
	if n != 0 && n != 1 {
		Raise(5)
	}
	on := n == 1
	if IsTextWriterActive() || !isTerminal(os.Stdout) || on == !cursorHidden {
		return
	}
	cursorHidden = !on
	if on {
		writeScreen("\033[?25h")
	} else {
		catchInterrupt()
		writeScreen("\033[?25l")
	}
}

// resetTerminal gives the terminal back as it was: scrolling, colors, cursor and keys.
func resetTerminal() {
	resetTextWindow()
	if !IsTextWriterActive() && isTerminal(os.Stdout) {
		resetTextColors()
	}
	ShowCursor(1)
	RestoreTerminal()
}

// catchInterrupt makes Ctrl-C give the terminal back as it was before it ends the program.
var catchInterrupt = sync.OnceFunc(func() {
	c := make(chan os.Signal, 1)
	for _, s := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGQUIT, syscall.SIGHUP} {
		if !signal.Ignored(s) { // nohup
			signal.Notify(c, s)
		}
	}
	go func() {
		s := <-c
		written := make(chan struct{})
		go func() {
			defer close(written)
			if isTerminal(os.Stdout) {
				_, _ = os.Stdout.WriteString("\0337\033[r\0338\033[0m\033[?25h")
			}
		}()
		select {
		case <-written:
		case <-time.After(200 * time.Millisecond): // the terminal takes no output after Ctrl-S
		}
		RestoreTerminal()
		// End by the signal itself: a shell script that runs the program stops only then.
		if s != syscall.SIGQUIT { // Go would write its stacks
			signal.Reset(s)
			if p, err := os.FindProcess(os.Getpid()); err == nil && p.Signal(s) == nil { // not on Windows
				time.Sleep(time.Second)
			}
		}
		os.Exit(130)
	}()
})

// resetTextWindow lets the whole terminal scroll again. The cursor stays.
func resetTextWindow() {
	oneRow = false
	if terminalRows {
		terminalRows = false
		writeScreen("\0337\033[r\0338")
	}
}

// ViewPrintReset is VIEW PRINT without arguments: text scrolls in all rows but the
// last one again.
func ViewPrintReset() {
	row, col, last := Out.row, Out.col, CurrentScreen.textRows()-1
	CurrentScreen.TextTop, CurrentScreen.TextBottom = 0, 0
	if terminalRows {
		resetTextWindow()
		limitTerminal()
	}
	if IsTextWriterActive() {
		setTextWindow(1, last)
		Locate(row+1, col+1) // the cursor stays
	}
	Out.last = last - 1
}

// screenPlaneInfo returns the bits-per-pixel-per-plane and number of planes
// for the current screen mode, matching QBasic's GET/PUT array format.
//
// QBasic stores sprite data in a planar format for EGA/VGA modes:
//
//	SCREEN 1  (CGA):   2 bits/pixel/plane, 1 plane
//	SCREEN 2  (CGA):   1 bit/pixel/plane,  1 plane
//	SCREEN 7  (EGA):   1 bit/pixel/plane,  4 planes
//	SCREEN 8,9,12 (EGA/VGA16): 1 bit/pixel/plane, 4 planes
//	SCREEN 13 (VGA256): 8 bits/pixel/plane, 1 plane
func screenPlaneInfo() (bppPerPlane int, planes int) {
	switch CurrentScreen.Mode {
	case 1:
		return 2, 1
	case 2, 11:
		return 1, 1
	case 7, 8, 9, 12:
		return 1, 4
	case 10:
		return 1, 2
	case 13:
		return 8, 1
	default:
		return 1, 4 // default to EGA-like
	}
}

// GraphicsGet captures a rectangular region of the framebuffer into an integer
// array using QBasic's planar GET/PUT format.
//
// QBasic format (int32 array):
//
//	arr[0]: low 16 bits = width * bitsPerPixelPerPlane, high 16 bits = height
//	arr[1..]: pixel data stored with planes interleaved per row:
//	          for each row: plane0 bytes, plane1 bytes, ..., planeN bytes
//	          each plane's row data is padded to byte boundary
//
// A too small array is error 5. An array of another element type
// holds the same bytes.
func GraphicsGet[T SpriteElement](fx1, fy1, fx2, fy2 float64, arr *[]T) {
	needGraphics()
	if arr == nil {
		return
	}
	var data []int32
	n := graphicsGet(fx1, fy1, fx2, fy2, &data)
	if n == 0 {
		return
	}
	raw, _ := binary.Append(nil, binary.LittleEndian, data) // cannot fail for fixed-size types
	var elem T
	size := binary.Size(elem)
	needed := (n + size - 1) / size
	for len(raw) < needed*size {
		raw = append(raw, 0)
	}
	if len(*arr) < needed {
		Raise(5)
	}
	_, _ = binary.Decode(raw, binary.LittleEndian, (*arr)[:needed])
}

// SpriteElement is an element type of the arrays of GET and PUT.
type SpriteElement interface {
	int16 | int32 | float32 | float64
}

// graphicsGet is GraphicsGet for []int32. It returns the number of bytes used.
func graphicsGet(fx1, fy1, fx2, fy2 float64, arr *[]int32) int {
	s := CurrentScreen
	fb := s.Framebuffer
	if fb == nil || arr == nil {
		return 0
	}
	x1, y1 := toScreen(fx1, fy1)
	x2, y2 := toScreen(fx2, fy2)
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	if left, top, right, bottom := s.visible(); x1 < left || y1 < top || x2 > right || y2 > bottom {
		Raise(5)
	}
	setLastPoint(fx2, fy2)
	w := x2 - x1 + 1
	h := y2 - y1 + 1
	bppPerPlane, planes := screenPlaneInfo()

	// Calculate how many bytes per row per plane.
	bitsPerRow := w * bppPerPlane
	bytesPerRow := (bitsPerRow + 7) / 8
	// Total data bytes: bytesPerRow * planes * height
	totalDataBytes := bytesPerRow * planes * h
	dataInt32s := (totalDataBytes + 3) / 4
	needed := 1 + dataInt32s // 1 header + data

	if len(*arr) < needed {
		*arr = make([]int32, needed)
	}
	// Clear the array (important for bit packing).
	for i := range *arr {
		(*arr)[i] = 0
	}

	// Header: low 16 bits = width * bppPerPlane, high 16 bits = height
	(*arr)[0] = int32(uint16(w*bppPerPlane)) | (int32(uint16(h)) << 16)

	gfxMu.Lock()
	defer gfxMu.Unlock()
	// Data is interleaved per row: for each row, store all planes' bytes.
	byteOffset := 0 // byte offset within data portion (after header's 4 bytes)
	for row := y1; row <= y2; row++ {
		for plane := 0; plane < planes; plane++ {
			bitInByte := 0
			var curByte byte
			for col := x1; col <= x2; col++ {
				var pixel byte
				if row >= 0 && row < len(fb) && col >= 0 && col < len(fb[row]) {
					pixel = fb[row][col]
				}
				// Extract the bits for this plane from the pixel value.
				var bits byte
				if planes > 1 {
					bits = (pixel >> uint(plane)) & 1
				} else {
					bits = pixel
				}
				// Pack bppPerPlane bits, MSB first.
				for b := bppPerPlane - 1; b >= 0; b-- {
					curByte = (curByte << 1) | ((bits >> uint(b)) & 1)
					bitInByte++
					if bitInByte == 8 {
						int32Idx := 1 + byteOffset/4
						byteInInt32 := byteOffset % 4
						(*arr)[int32Idx] |= int32(curByte) << uint(byteInInt32*8)
						byteOffset++
						bitInByte = 0
						curByte = 0
					}
				}
			}
			// Pad remaining bits in the last byte of this row-plane to a full byte.
			if bitInByte > 0 {
				curByte <<= uint(8 - bitInByte)
				int32Idx := 1 + byteOffset/4
				byteInInt32 := byteOffset % 4
				(*arr)[int32Idx] |= int32(curByte) << uint(byteInInt32*8)
				byteOffset++
			}
		}
	}
	return 4 + totalDataBytes
}

// GraphicsPut draws sprite data from an integer array onto the framebuffer.
// Uses QBasic's planar GET/PUT format with planes interleaved per row.
//
// QBasic format: arr[0] header = (width*bppPerPlane) | (height<<16),
// arr[1..] pixel data with planes interleaved per row:
// for each row: plane0 bytes, plane1 bytes, ..., planeN bytes.
//
// action: "PSET", "PRESET", "AND", "OR", "XOR" (default "XOR").
func GraphicsPut[T SpriteElement](fx, fy float64, arr []T, action string) {
	needGraphics()
	raw, _ := binary.Append(nil, binary.LittleEndian, arr) // cannot fail for fixed-size types
	for len(raw)%4 != 0 {
		raw = append(raw, 0)
	}
	data := make([]int32, len(raw)/4)
	_, _ = binary.Decode(raw, binary.LittleEndian, data)
	graphicsPut(fx, fy, data, action)
}

// graphicsPut is GraphicsPut for []int32.
func graphicsPut(fx, fy float64, arr []int32, action string) {
	s := CurrentScreen
	fb := s.Framebuffer
	if fb == nil || len(arr) < 1 {
		return
	}

	x, y := toScreen(fx, fy)

	// Decode QBasic header.
	header := arr[0]
	widthBits := int(uint16(header & 0xFFFF))
	h := int(uint16((header >> 16) & 0xFFFF))
	bppPerPlane, planes := screenPlaneInfo()

	if bppPerPlane == 0 || widthBits == 0 || h == 0 {
		return
	}
	w := widthBits / bppPerPlane
	if w <= 0 || h <= 0 {
		return
	}
	if left, top, right, bottom := s.visible(); x < left || y < top || x+w-1 > right || y+h-1 > bottom {
		Raise(5)
	}
	setLastPoint(fx, fy)

	// First pass: decode all pixel values from the interleaved planar data.
	pixels := make([][]byte, h)
	for r := range pixels {
		pixels[r] = make([]byte, w)
	}

	byteOffset := 0 // byte offset within data portion
	for row := 0; row < h; row++ {
		for plane := 0; plane < planes; plane++ {
			bitInByte := 8 // force read first byte
			var curByte byte
			for col := 0; col < w; col++ {
				var val byte
				for b := bppPerPlane - 1; b >= 0; b-- {
					if bitInByte >= 8 {
						// Read next byte from the int32 array.
						int32Idx := 1 + byteOffset/4
						byteInInt32 := byteOffset % 4
						if int32Idx < len(arr) {
							curByte = byte((arr[int32Idx] >> uint(byteInInt32*8)) & 0xFF)
						} else {
							curByte = 0
						}
						byteOffset++
						bitInByte = 0
					}
					// Extract MSB first.
					bit := (curByte >> 7) & 1
					curByte <<= 1
					bitInByte++
					val = (val << 1) | bit
				}
				// Combine into pixel: for planar modes, each plane contributes
				// one bit at position `plane` in the pixel value.
				if planes > 1 {
					pixels[row][col] |= val << uint(plane)
				} else {
					pixels[row][col] = val
				}
			}
			// Row-plane padding: discard remaining bits in the current byte.
			// The byte was already read (byteOffset incremented), so just
			// reset bitInByte to force a fresh byte read for the next plane/row.
			bitInByte = 8
		}
	}

	// Second pass: apply pixels to framebuffer.
	gfxMu.Lock()
	defer gfxMu.Unlock()
	gfxChanged = true
	for row := 0; row < h; row++ {
		dy := y + row
		if dy < 0 || dy >= len(fb) {
			continue
		}
		for col := 0; col < w; col++ {
			dx := x + col
			if dx < 0 || dx >= len(fb[dy]) {
				continue
			}
			if s.ViewportActive && (dx < s.ViewX1 || dx > s.ViewX2 || dy < s.ViewY1 || dy > s.ViewY2) {
				continue
			}
			pixel := pixels[row][col]
			switch action {
			case "PSET":
				fb[dy][dx] = pixel
			case "PRESET":
				// Inverse within the colours of the mode.
				fb[dy][dx] = byte(s.Colors-1) - pixel&byte(s.Colors-1)
			case "AND":
				fb[dy][dx] &= pixel
			case "OR":
				fb[dy][dx] |= pixel
			default: // "XOR"
				fb[dy][dx] ^= pixel
			}
		}
	}
}

// spriteElements returns the elements of an array with two or more dimensions
// in the order of BASIC: the first subscript changes fastest.
func spriteElements[T SpriteElement](arr reflect.Value) []*T {
	n := arr.Len()
	var elems []*T
	if arr.Type().Elem().Kind() != reflect.Slice {
		for i := range n {
			elems = append(elems, arr.Index(i).Addr().Interface().(*T))
		}
		return elems
	}
	rows := make([][]*T, n)
	for i := range rows {
		rows[i] = spriteElements[T](arr.Index(i))
	}
	for k := 0; n > 0 && k < len(rows[0]); k++ {
		for _, row := range rows {
			elems = append(elems, row[k])
		}
	}
	return elems
}

// spritePart returns the elements of arr, a slice of slices, from the element
// with the given Go index on, or all without an index.
func spritePart[T SpriteElement](arr any, index []int) []*T {
	v := reflect.ValueOf(arr)
	elems := spriteElements[T](v)
	offset, stride := 0, 1
	for _, i := range index {
		if v.Kind() != reflect.Slice || i < 0 || i >= v.Len() {
			Raise(9)
		}
		offset += i * stride
		stride *= v.Len()
		v = v.Index(i)
	}
	return elems[offset:]
}

// GraphicsGetMulti is GraphicsGet for an array with two or more dimensions. The
// sprite starts at the element with the given Go index, or at the first one.
func GraphicsGetMulti[T SpriteElement](x1, y1, x2, y2 float64, arr any, index ...int) {
	part := spritePart[T](arr, index)
	data := make([]T, len(part))
	for i, p := range part {
		data[i] = *p
	}
	GraphicsGet(x1, y1, x2, y2, &data)
	for i, p := range part {
		*p = data[i]
	}
}

// GraphicsPutMulti is GraphicsPut for such an array.
func GraphicsPutMulti[T SpriteElement](x, y float64, arr any, action string, index ...int) {
	GraphicsPut(x, y, SpriteValues[T](arr, index...), action)
}

// SpriteValues returns the values of such an array, from the element with the
// given Go index on, in the order of BASIC.
func SpriteValues[T SpriteElement](arr any, index ...int) []T {
	part := spritePart[T](arr, index)
	data := make([]T, len(part))
	for i, p := range part {
		data[i] = *p
	}
	return data
}
