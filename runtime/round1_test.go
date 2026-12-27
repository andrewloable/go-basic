package runtime

import (
	"strings"
	"testing"
)

// Pictures and errors that were compared with PC-BASIC.

func TestDrawingLikePCBasic(t *testing.T) {
	defer ScreenMode(0)
	for _, tc := range []struct {
		name  string
		mode  int
		draw  func()
		x, y  float64
		color float64
	}{
		{"line from top to bottom", 7, func() { DrawLine(4, 7, 22, 6, 1, "") }, 13, 6, 1},
		{"DRAW uses the last color", 7, func() { Pset(20, 20, 1); Draw("U5") }, 20, 17, 1},
		{"VIEW centres the last point", 1, func() { ViewPort(2, 2, 30, 30, -1, -1); Pset(LastX(), LastY(), 1) }, 15, 15, 1},
		{"VIEW without area too", 1, func() { Pset(3, 3, 1); ViewReset(); Pset(LastX(), LastY(), 2) }, 160, 100, 2},
		{"CLS centres an odd viewport", 7, func() { ViewPort(1, 7, 17, 53, -1, -1); Cls(-1); Pset(LastX(), LastY(), 2) }, 9, 24, 2},
		{"radius 5.5 is 6", 7, func() { Circle(20, 20, 5.5, 1, 0, 0, 1) }, 26, 20, 1},
		{"x radius 5.5 is 6", 7, func() { Circle(15, 16, 11, 1, 0, 0, 2) }, 9, 16, 1},
		{"BN moves and comes back", 7, func() { Draw("BM50,50C1BNR5D3") }, 53, 50, 0},
		{"BN draws from the old point", 7, func() { Draw("BM50,50C1BNR5D3") }, 50, 53, 1},
		{"B stays for the next move", 7, func() { Draw("BM50,50BC1R5") }, 53, 50, 0},
		{"color above the highest", 1, func() { Pset(1, 1, 4) }, 1, 1, 3},
		{"PRESET after COLOR", 7, func() { SetColor(15, 1); Pset(3, 3, GetBackgroundColor()) }, 3, 3, 0},
	} {
		ScreenMode(tc.mode)
		tc.draw()
		if got := Point(tc.x, tc.y); got != tc.color {
			t.Errorf("%s: pixel (%v,%v) = %v, want %v", tc.name, tc.x, tc.y, got, tc.color)
		}
	}
}

func TestGraphicsArgumentErrors(t *testing.T) {
	defer ScreenMode(0)
	sprite := make([]int16, 100)
	for name, f := range map[string]func(){
		"PSET color -1":  func() { Pset(1, 1, -1) },
		"PSET color 256": func() { Pset(1, 1, 256) },
		"PAINT border":   func() { Paint(1, 1, 1, -1) },
		"radius -3":      func() { Circle(9, 9, -3, 1, 0, 0, 1) },
		"arc end 7":      func() { Circle(9, 9, 3, 1, 0, 7, 1) },
		"GET":            func() { GraphicsGet(-1, 1, 5, 5, &sprite) },
		"PUT":            func() { GraphicsGet(1, 1, 5, 5, &sprite); GraphicsPut(317, 1, sprite, "PSET") },
		"WINDOW":         func() { SetWindow(1, 1, 1, 5, false) },
		"VIEW":           func() { ViewPort(1, 1, 1, 9, -1, -1) },
		"PMAP 4":         func() { Pmap(1, 4) },
		"POINT 4":        func() { PointInfo(4) },
		"COLOR 16":       func() { SetColor(16, -1) },
		"COLOR ,16":      func() { SetColor(-1, 16) },
		"CLS 3":          func() { Cls(3) },
		"PALETTE 16,1":   func() { PaletteRemap(16, 1) },
		"PALETTE 1,64":   func() { PaletteRemap(1, 64) },
		"PALETTE 1,-2":   func() { PaletteRemap(1, -2) },
	} {
		ScreenMode(7)
		if code := raised(t, f); code != 5 {
			t.Errorf("%s: error %d, want 5", name, code)
		}
	}
	for _, cmd := range []string{"Q5", "!", "U5.5", "U5,R5", "S0", "S256", "A4", "A-1", "T5", "M5", "M5,", "P1", "P-1,1", "M10000,5", "C", "S", "A", "TA"} {
		ScreenMode(7)
		if code := raised(t, func() { Draw(cmd) }); code != 5 {
			t.Errorf("DRAW %q: error %d, want 5", cmd, code)
		}
	}
	ScreenMode(2)
	if code := raised(t, func() { SetColor(1, -1) }); code != 5 {
		t.Errorf("COLOR in SCREEN 2: error %d, want 5", code)
	}
	// 2 pi in SINGLE is a little more than in DOUBLE.
	Circle(9, 9, 3, 1, 0, float64(float32(6.283186)), 1)
}

// A character in the last column of the last row does not scroll the screen, but
// the next one does. A new line after a full row leaves an empty row, as anywhere.
func TestLastCell(t *testing.T) {
	tb := NewTextBuffer(4, 3)
	tb.setRegion(0, 2)
	put := func(s string) {
		for i := range len(s) {
			tb.PutChar(s[i])
		}
	}
	check := func(want string) {
		t.Helper()
		got := ""
		for _, row := range tb.Cells {
			for _, c := range row {
				got += string(rune(c.Char))
			}
		}
		if got != want {
			t.Errorf("screen %q, want %q", got, want)
		}
	}
	put("top\n\nabcd")
	check("top     abcd")
	put("e")
	check("    abcde   ")
	put("fgh\n")
	check("efgh        ")
	put("ijkl")
	tb.SetCursor(0, 0)
	put("T")
	check("Tfgh    ijkl")
}

func TestVGAColors(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(13)
	if n := len(CurrentScreen.Palette); n != 256 {
		t.Fatalf("%d colors", n)
	}
	for i, want := range map[int]Color{
		15: {255, 255, 255}, 16: {0, 0, 0}, 31: {255, 255, 255}, 32: {0, 0, 255}, 40: {255, 0, 0},
		44: {255, 255, 0}, 48: {0, 255, 0}, 104: {0, 0, 113}, 255: {0, 0, 0},
	} {
		if got := CurrentScreen.Palette[i]; got != want {
			t.Errorf("color %d = %v, want %v", i, got, want)
		}
	}
}

func TestTextColorInGraphics(t *testing.T) {
	pretendWindow(t)
	ScreenMode(13)
	SetColor(40, -1)
	Out.Item("\xdb")
	if got := Point(3, 3); got != 40 {
		t.Errorf("SCREEN 13: text has color %v, want 40", got)
	}
	ScreenMode(9)
	SetColor(14, 1)
	Out.Item("\xdb ")
	if a, b := Point(3, 3), Point(12, 3); a != 14 || b != 0 {
		t.Errorf("SCREEN 9: text %v on %v, want 14 on 0", a, b)
	}
	if got := CurrentScreen.Palette[0]; got != (Color{0, 0, 170}) {
		t.Errorf("background = %v, want blue", got)
	}
}

// The text of SCREEN 12 has 30 rows of 16 pixels, and CSRLIN follows them.
func TestThirtyRows(t *testing.T) {
	pretendWindow(t)
	row := func(want int) {
		t.Helper()
		if got := Out.Row(); got != want {
			t.Errorf("CSRLIN = %d, want %d", got, want)
		}
	}
	lines := func(n int) {
		for range n {
			Out.Item("x")
			Out.Newline()
		}
	}
	ScreenMode(12)
	lines(27)
	row(28)
	lines(10)
	row(29)
	ViewPrint(10, 20)
	row(10)
	lines(40)
	row(20)
	DrawLine(0, 0, 639, 479, 4, "BF")
	Cls(2)
	row(10)
	for y, want := range map[float64]float64{143: 4, 144: 0, 319: 0, 320: 4} {
		if got := Point(5, y); got != want {
			t.Errorf("CLS 2: pixel row %v = %v, want %v", y, got, want)
		}
	}
	Cls(0)
	row(10)
	ViewPrintReset()
	Locate(30, 1)
	lines(2)
	row(29)
	if a, b := rowText(27), rowText(29); a != "x" || b != "x" {
		t.Errorf("rows 28 and 30 = %q, %q, want x", a, b)
	}
	ScreenMode(9)
	lines(30)
	row(24)
}

// A circle is round on a 4:3 screen. The radii are those of PC-BASIC.
func TestDefaultAspect(t *testing.T) {
	defer ScreenMode(0)
	for mode, want := range map[int][2]int{1: {60, 50}, 2: {100, 42}, 9: {100, 73}, 12: {100, 100}} {
		ScreenMode(mode)
		x, y := CurrentScreen.Width/2, CurrentScreen.Height/2
		Circle(float64(x), float64(y), float64(want[0]), 1, 0, 0, DefaultAspect())
		if Point(float64(x), float64(y-want[1])) != 1 || Point(float64(x), float64(y-want[1]-1)) != 0 || Point(float64(x+want[0]), float64(y)) != 1 {
			t.Errorf("SCREEN %d: the circle is not %d pixels high", mode, 2*want[1]+1)
		}
	}
}

func TestKeyLine(t *testing.T) {
	for in, want := range map[string]string{"abc": "abc", "\u00e9t\u00e9": "\x82t\x82", "\u4e2d": "?", "\x82": "\x82"} {
		if got := keyLine(in); got != want {
			t.Errorf("keyLine(%q) = %q, want %q", in, got, want)
		}
	}
}

// Text windows: CLS clears only the window, and the cursor stays inside.
func TestTextWindow(t *testing.T) {
	for _, mode := range []int{0, 9} {
		pretendWindow(t)
		ScreenMode(9)
		ScreenMode(mode)
		Out.Item("title")
		ViewPrint(5, 10)
		Out.Item("gone, and longer")
		Cls(-1)
		Out.Item("text")
		if a, b, r := rowText(0), rowText(4), Out.Row(); a != "title" || b != "text" || r != 5 {
			t.Errorf("SCREEN %d: rows 1 and 5 = %q, %q, CSRLIN %d; want title, text, 5", mode, a, b, r)
		}
		if code := raised(t, func() { Locate(12, 1) }); code != 5 {
			t.Errorf("SCREEN %d: LOCATE outside: error %d, want 5", mode, code)
		}
		Locate(25, 1)
		Out.Item("status")
		Out.Newline()
		if a, r := rowText(24), Out.Row(); a != "status" || r != 10 {
			t.Errorf("SCREEN %d: row 25 = %q, CSRLIN %d, want status, 10", mode, a, r)
		}
		Locate(7, 3)
		ViewPrintReset()
		if r, c := Out.Row(), Out.Pos(); r != 7 || c != 3 {
			t.Errorf("SCREEN %d: cursor %d,%d after VIEW PRINT, want 7,3", mode, r, c)
		}
	}
}

func TestInputAcrossRows(t *testing.T) {
	pretendWindow(t)
	ScreenMode(1) // 40 columns
	for range 44 {
		WindowKey("x")
	}
	for range 8 {
		WindowKey("\x08")
	}
	for range 4 {
		WindowKey("y")
	}
	WindowKey("\r")
	line, _ := InputPrompt("")
	if want := strings.Repeat("x", 36) + "yyyy"; line != want || rowText(0)+rowText(1) != want || Out.Row() != 3 {
		t.Errorf("line %q, rows %q, %q, CSRLIN %d", line, rowText(0), rowText(1), Out.Row())
	}
	Out.Item("A\aB")
	if got := rowText(2); got != "AB" {
		t.Errorf("row 3 = %q, want AB", got)
	}
}

// A trapped error leaves the viewport and the last point.
func TestStateAfterError(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(7)
	ViewPort(10, 10, 100, 100, -1, -1)
	Pset(5, 6, 1)
	for name, f := range map[string]func(){
		"VIEW":   func() { ViewPort(20, 20, 200, 150, 300, -1) },
		"CIRCLE": func() { Circle(50, 50, -1, 1, 0, 0, 1) },
		"PAINT":  func() { Paint(50, 50, 1, 300) },
	} {
		if code := raised(t, f); code != 5 || LastX() != 5 || LastY() != 6 {
			t.Errorf("%s: error %d, last point %v,%v, want 5 and 5,6", name, code, LastX(), LastY())
		}
	}
	Pset(110, 110, 3) // outside the viewport
	ViewReset()
	if got := Point(120, 120); got != 0 {
		t.Errorf("the viewport is gone: pixel %v", got)
	}
	sprite := make([]int16, 100)
	GraphicsGet(10, 10, 20, 20, &sprite)
	if LastX() != 20 || LastY() != 20 {
		t.Errorf("last point after GET %v,%v, want 20,20", LastX(), LastY())
	}
	DrawLineStep(10.4, 10, .4, 5, 1, "")
	if LastX() != 10 {
		t.Errorf("LINE (10.4,10)-STEP(.4,5) ends at %v, want 10", LastX())
	}
}
