package runtime

import (
	"math"
	"testing"
)

// PAINT inside of an ellipse, or of a slice of one, must not flow out.
func TestCircleIsClosed(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(12)
	leaks := func(what string, r int, aspect, start, end float64, dx, dy int) {
		clearFramebuffer()
		Circle(320, 240, float64(r), 5, start, end, aspect)
		if dx != 0 && Point(float64(320+dx), float64(240+dy)) == 5 {
			return // the slice is too thin to paint
		}
		Paint(float64(320+dx), float64(240+dy), 3, 5)
		if Point(0, 0) != 0 {
			t.Errorf("%s with radius %d and aspect %g has a gap", what, r, aspect)
		}
	}
	for _, aspect := range []float64{.25, .5, .75, .83, 1, 1.2, 1.5, 2} {
		for r := 4; r <= 100; r++ {
			leaks("circle", r, aspect, 0, 0, 0, 0)
			leaks("arc", r, aspect, .001, 2*math.Pi, 0, 0)
			if r >= 16 {
				leaks("slice", r, aspect, -.1, -1.5, r/8, -r/8)
			}
		}
	}
}

func TestScreen1Color(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(1)
	cga := defaultPalette(16)
	check := func(want ...int) {
		t.Helper()
		for i, c := range want {
			if CurrentScreen.Palette[i] != cga[c] {
				t.Errorf("palette[%d] = %v, want color %d", i, CurrentScreen.Palette[i], c)
			}
		}
		if fg := GetForegroundColor(); fg != 3 || CurrentScreen.DrawColor != 3 || GetBackgroundColor() != 0 {
			t.Errorf("drawing colors = %v, %d, %v, want 3, 3, 0", fg, CurrentScreen.DrawColor, GetBackgroundColor())
		}
	}
	check(0, 11, 13, 15)
	SetColor(1, 0)
	check(1, 10, 12, 14)
	SetColor(-1, 1)
	check(1, 11, 13, 15)
	SetColor(4, -1)
	check(4, 11, 13, 15)
	if textColored {
		t.Error("COLOR in SCREEN 1 changed the text colors")
	}
}

func TestScreenResetsTextColors(t *testing.T) {
	pretendWindow(t)
	ScreenMode(12)
	SetColor(11, 1)
	ScreenMode(0)
	tb := TextBuf.Load()
	tb.mu.Lock()
	defer tb.mu.Unlock()
	if tb.CurFg != 7 || tb.CurBg != 0 {
		t.Errorf("text colors after SCREEN 0 = %d, %d, want 7, 0", tb.CurFg, tb.CurBg)
	}
}
