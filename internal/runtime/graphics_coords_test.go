package runtime

import (
	"math"
	"testing"
)

// wantPixel checks one framebuffer position (screen coordinates).
func wantPixel(t *testing.T, x, y int, want byte) {
	t.Helper()
	if got := CurrentScreen.Framebuffer[y][x]; got != want {
		t.Errorf("Framebuffer[%d][%d] = %d, want %d", y, x, got, want)
	}
}

func wantLast(t *testing.T, x, y float64) {
	t.Helper()
	if math.Abs(LastX()-x) > 1e-9 || math.Abs(LastY()-y) > 1e-9 {
		t.Errorf("last point = (%g,%g), want (%g,%g)", LastX(), LastY(), x, y)
	}
}

// --- VIEW ---

func TestViewRelative(t *testing.T) {
	ScreenMode(9)
	ViewPort(10, 10, 50, 50, -1, -1)
	Pset(5, 5, 3)
	wantPixel(t, 15, 15, 3)
	if got := Point(5, 5); got != 3 {
		t.Errorf("Point(5,5) = %g, want 3", got)
	}
	wantLast(t, 5, 5)
}

func TestViewScreenIsAbsolute(t *testing.T) {
	ScreenMode(9)
	ViewPortScreen(10, 10, 50, 50, -1, -1)
	Pset(15, 15, 3)
	Pset(5, 5, 3)
	wantPixel(t, 15, 15, 3)
	wantPixel(t, 5, 5, 0)
}

func TestViewClips(t *testing.T) {
	ScreenMode(9)
	ViewPort(10, 10, 50, 50, -1, -1)
	Pset(100, 100, 3)
	wantPixel(t, 110, 110, 0)
	Paint(100, 100, 3, 3)
	wantPixel(t, 110, 110, 0)
	Paint(0, 0, 4, 4)
	wantPixel(t, 50, 50, 4)
	wantPixel(t, 51, 50, 0)
}

func TestViewReversedCornersClip(t *testing.T) {
	ScreenMode(9)
	ViewPort(50, 50, 10, 10, -1, -1)
	Pset(5, 5, 3)
	wantPixel(t, 15, 15, 3)
}

func TestViewNoFillKeepsPixels(t *testing.T) {
	ScreenMode(9)
	Pset(20, 20, 3)
	ViewPort(10, 10, 50, 50, -1, -1)
	wantPixel(t, 20, 20, 3)
	wantPixel(t, 9, 9, 0)
}

func TestViewReset(t *testing.T) {
	ScreenMode(9)
	ViewPort(10, 10, 50, 50, -1, -1)
	ViewReset()
	Pset(200, 200, 3)
	wantPixel(t, 200, 200, 3)
}

// A second VIEW uses screen coordinates and is not clipped by the first.
func TestViewTwice(t *testing.T) {
	ScreenMode(9)
	ViewPort(10, 10, 50, 50, -1, -1)
	ViewPort(100, 100, 150, 150, 2, 7)
	wantPixel(t, 100, 100, 2)
	wantPixel(t, 99, 99, 7)
}

func TestDrawMoveInViewport(t *testing.T) {
	ScreenMode(9)
	ViewPort(10, 10, 50, 50, -1, -1)
	Draw("C3 BM5,5 R2")
	wantPixel(t, 15, 15, 3)
	wantPixel(t, 17, 15, 3)
	wantLast(t, 7, 5)
}

func TestGetPutInViewport(t *testing.T) {
	ScreenMode(9)
	ViewPort(10, 10, 50, 50, -1, -1)
	Pset(1, 1, 5)
	sprite := make([]int32, 100)
	GraphicsGet(0, 0, 3, 3, &sprite)
	GraphicsPut(20, 20, sprite, "PSET")
	wantPixel(t, 31, 31, 5)
	GraphicsPut(39, 39, sprite, "PSET") // half outside
	wantPixel(t, 50, 50, 5)
	GraphicsPut(40, 40, sprite, "PSET") // pixel (1,1) falls outside
	wantPixel(t, 51, 51, 0)
}

// --- last point, arcs, PRESET ---

func TestLastPoint(t *testing.T) {
	ScreenMode(9)
	DrawLine(1, 2, 30, 40, 1, "")
	wantLast(t, 30, 40)
	DrawLine(50, 60, 5, 6, 1, "BF")
	wantLast(t, 5, 6)
	Paint(100, 90, 3, 3)
	wantLast(t, 100, 90)
	Pset(-7, 1000, 1) // outside the screen is allowed
	wantLast(t, -7, 1000)
}

func TestCircleSetsLastPoint(t *testing.T) {
	ScreenMode(9)
	Circle(200, 200, 10, 3, 0, 0, 1)
	wantLast(t, 200, 200)
	Circle(210, 200, 10, 3, -1, -2, 1)
	wantLast(t, 210, 200)
}

func TestArcIsCounterClockwise(t *testing.T) {
	ScreenMode(9)
	Circle(100, 100, 50, 3, 0.5, math.Pi/2, 1)
	wantPixel(t, 100, 50, 3)
	wantPixel(t, 100, 150, 0)
}

func TestArcNegativeAnglesDrawRadius(t *testing.T) {
	ScreenMode(9)
	Circle(100, 100, 50, 3, -math.Pi/2, -math.Pi, 1)
	wantPixel(t, 100, 50, 3)
	wantPixel(t, 100, 75, 3) // line to the start
	wantPixel(t, 75, 100, 3) // line to the end
	wantPixel(t, 125, 100, 0)

	ScreenMode(9)
	Circle(100, 100, 50, 3, math.Pi/2, math.Pi, 1)
	wantPixel(t, 100, 75, 0)
	wantPixel(t, 75, 100, 0)
}

func TestPutPreset(t *testing.T) {
	for _, tc := range []struct {
		mode        int
		color, want byte
	}{{9, 0, 15}, {9, 5, 10}, {1, 1, 2}, {13, 0, 255}} {
		ScreenMode(tc.mode)
		Pset(0, 0, float64(tc.color))
		sprite := make([]int32, 100)
		GraphicsGet(0, 0, 0, 0, &sprite)
		GraphicsPut(10, 10, sprite, "PRESET")
		wantPixel(t, 10, 10, tc.want)
	}
}

// --- WINDOW ---

func TestWindowMapsCentre(t *testing.T) {
	ScreenMode(9)
	SetWindow(0, 0, 1, 1, false)
	Pset(0.5, 0.5, 3)
	wantPixel(t, 320, 174, 3) // 319.5 and 174.5, rounded to even
	if got := Point(0.5, 0.5); got != 3 {
		t.Errorf("Point = %g, want 3", got)
	}
}

func TestWindowYAxisUp(t *testing.T) {
	ScreenMode(9)
	SetWindow(1, 1, 0, 0, false) // the order of the corners does not matter
	Pset(0, 1, 3)
	Pset(1, 0, 4)
	wantPixel(t, 0, 0, 3)
	wantPixel(t, 639, 349, 4)
}

func TestWindowScreenYAxisDown(t *testing.T) {
	ScreenMode(9)
	SetWindow(0, 1, 1, 0, true)
	Pset(0, 0, 3)
	Pset(1, 1, 4)
	wantPixel(t, 0, 0, 3)
	wantPixel(t, 639, 349, 4)
}

func TestWindowInViewport(t *testing.T) {
	for _, view := range []func(x1, y1, x2, y2, fill, border float64){ViewPort, ViewPortScreen} {
		ScreenMode(9)
		view(100, 100, 200, 150, -1, -1)
		SetWindow(0, 0, 10, 10, false)
		Pset(0, 0, 3)
		Pset(10, 10, 4)
		Pset(5, 5, 5)
		wantPixel(t, 100, 150, 3)
		wantPixel(t, 200, 100, 4)
		wantPixel(t, 150, 125, 5)
	}
}

func TestWindowReset(t *testing.T) {
	ScreenMode(9)
	SetWindow(0, 0, 1, 1, false)
	WindowReset()
	Pset(20, 30, 3)
	wantPixel(t, 20, 30, 3)

	SetWindow(0, 0, 1, 1, false)
	Cls(0)
	if !CurrentScreen.WindowActive {
		t.Error("CLS must keep the mapping")
	}
	ScreenMode(9)
	Pset(20, 30, 3)
	wantPixel(t, 20, 30, 3)
}

func TestWindowIgnoresEmptyArea(t *testing.T) {
	ScreenMode(9)
	SetWindow(1, 0, 1, 5, false)
	Pset(20, 30, 3)
	wantPixel(t, 20, 30, 3)
}

func TestWindowCircleRadius(t *testing.T) {
	ScreenMode(1)
	SetWindow(-1, -1, 1, 1, false)
	Circle(0, 0, 0.5, 3, 0, 0, 1)
	wantPixel(t, 160+80, 100, 3) // 0.5 * 319/2 = 79.75
	wantPixel(t, 160, 100-80, 3)
}

func TestWindowGetPut(t *testing.T) {
	ScreenMode(9)
	Pset(0, 349, 5)
	SetWindow(0, 0, 639, 349, false)
	sprite := make([]int32, 100)
	GraphicsGet(0, 0, 3, 3, &sprite)
	if sprite[0] != 4|4<<16 {
		t.Errorf("sprite header = %#x, want 4x4 pixels", sprite[0])
	}
	GraphicsPut(100, 249, sprite, "PSET") // upper left corner at screen (100,100)
	wantPixel(t, 100, 103, 5)
}

// Small steps must not be lost to rounding.
func TestWindowLastPointIsExact(t *testing.T) {
	ScreenMode(9)
	SetWindow(0, 0, 10, 10, false)
	Pset(0, 0, 1)
	for i := 0; i < 1000; i++ {
		Pset(LastX()+0.001, LastY(), 1)
	}
	wantLast(t, 1, 0)

	WindowReset() // the last point is now in pixels
	wantLast(t, 64, 349)
}

func TestPmap(t *testing.T) {
	ScreenMode(9)
	if got := Pmap(12, 0); got != 12 {
		t.Errorf("Pmap without WINDOW = %g, want 12", got)
	}
	SetWindow(0, 0, 1, 1, false)
	for _, tc := range []struct {
		v    float64
		n    int
		want float64
	}{
		{0, 0, 0}, {1, 0, 639}, {0, 1, 349}, {1, 1, 0},
		{0, 2, 0}, {639, 2, 1}, {0, 3, 1}, {349, 3, 0},
	} {
		if got := Pmap(tc.v, tc.n); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("Pmap(%g, %d) = %g, want %g", tc.v, tc.n, got, tc.want)
		}
	}
}
