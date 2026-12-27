package runtime

import "testing"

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
// the next one does, and a new line moves on by one row only.
func TestLastCell(t *testing.T) {
	tb := NewTextBuffer(4, 3)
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
	check("abcdefgh    ")
	put("ijkl")
	tb.SetCursor(0, 0)
	put("T")
	check("Tbcdefghijkl")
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
