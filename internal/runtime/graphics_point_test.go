package runtime

import (
	"math"
	"testing"
)

func TestPointOutside(t *testing.T) {
	ScreenMode(9)
	check := func(x, y, want float64) {
		t.Helper()
		if got := Point(x, y); got != want {
			t.Errorf("Point(%g,%g) = %g, want %g", x, y, got, want)
		}
	}
	check(-1, 5, -1)
	check(5, -1, -1)
	check(640, 5, -1)
	check(5, 350, -1)
	check(639, 349, 0)

	Pset(5, 5, 3)
	ViewPortScreen(10, 10, 50, 50, -1, -1)
	check(5, 5, -1)
	check(10, 10, 0)
	ViewPort(10, 10, 50, 50, -1, -1)
	check(-5, -5, -1)
	check(41, 0, -1)
	check(40, 40, 0)
}

func TestPointInfo(t *testing.T) {
	check := func(want ...float64) {
		t.Helper()
		for n, w := range want {
			if got := PointInfo(n); math.Abs(got-w) > 1e-9 {
				t.Errorf("PointInfo(%d) = %g, want %g", n, got, w)
			}
		}
	}
	ScreenMode(9)
	Pset(10, 20, 3)
	check(10, 20, 10, 20, 0)

	SetWindow(0, 0, 1, 1, false)
	Pset(1, 0.25, 3)
	check(639, 262, 1, 0.25) // 0.75 * 349 = 261.75

	WindowReset()
	ViewPort(100, 100, 200, 150, -1, -1)
	Pset(5, 6, 3)
	check(5, 6, 5, 6)
	SetWindow(0, 0, 10, 10, false)
	Pset(5, 10, 3)
	check(50, 0, 5, 10)
}

func TestClsClearsViewportOnly(t *testing.T) {
	for _, tc := range []struct {
		mode            int
		inside, outside byte
	}{{-1, 0, 4}, {1, 0, 4}, {0, 0, 0}} {
		ScreenMode(9)
		Pset(300, 300, 4)
		Pset(51, 50, 4)
		Pset(50, 50, 4)
		Pset(20, 20, 4)
		ViewPort(10, 10, 50, 50, -1, -1)
		Cls(tc.mode)
		wantPixel(t, 20, 20, tc.inside)
		wantPixel(t, 50, 50, tc.inside)
		wantPixel(t, 51, 50, tc.outside)
		wantPixel(t, 300, 300, tc.outside)
	}

	ScreenMode(9)
	Pset(300, 300, 4)
	Cls(-1) // no viewport
	wantPixel(t, 300, 300, 0)

	ScreenMode(9)
	ViewPort(-10, 340, 700, 400, -1, -1) // larger than the screen
	Cls(-1)                              // must not panic
}

func TestLastPointAfterScreen(t *testing.T) {
	ScreenMode(9)
	wantLast(t, 320, 175)
	ScreenMode(13)
	wantLast(t, 160, 100)

	ScreenMode(9)
	for _, mode := range []int{-1, 0, 1} {
		Pset(1, 2, 3)
		Cls(mode)
		wantLast(t, 320, 175)
	}
	Pset(1, 2, 3)
	Cls(2) // text only
	wantLast(t, 1, 2)

	ViewPort(100, 100, 200, 150, -1, -1)
	Pset(1, 2, 3)
	Cls(-1)
	wantLast(t, 50, 25)
	SetWindow(0, 0, 10, 10, false)
	Pset(1, 2, 3)
	Cls(-1)
	wantLast(t, 5, 5)
}
