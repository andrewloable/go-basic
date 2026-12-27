package runtime

import (
	"math"
	"math/bits"
	"math/rand"
	"testing"
	"time"
)

// screenPixels returns a copy of the framebuffer.
func screenPixels() string {
	var all []byte
	for _, row := range CurrentScreen.Framebuffer {
		all = append(all, row...)
	}
	return string(all)
}

// plainLine is styledLine without clipping.
func plainLine(x0, y0, x1, y1 int, color byte, style uint16) uint16 {
	dx, dy, sx, sy := x1-x0, y1-y0, 1, 1
	if dx < 0 {
		dx, sx = -dx, -1
	}
	if dy < 0 {
		dy, sy = -dy, -1
	}
	for err := dx - dy; ; {
		if style&0x8000 != 0 {
			pset(x0, y0, color)
		}
		style = bits.RotateLeft16(style, 1)
		if x0 == x1 && y0 == y1 {
			return style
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

// A line that starts or ends outside the screen has the same pixels and the same
// pattern as if all its points were drawn.
func TestClippedLine(t *testing.T) {
	defer ScreenMode(0)
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 1000; i++ {
		size := []int{10, 400, 3000}[i%3]
		coord := func() int { return r.Intn(2*size+1) - size + 100 }
		x0, y0, x1, y1, style := coord(), coord(), coord(), coord(), uint16(r.Intn(1<<16))
		if i%10 == 0 {
			y1 = y0 + x1 - x0 // a diagonal
		}
		if i%50 == 0 {
			ScreenMode(13)
			if i%100 == 0 {
				ViewPort(20, 30, 200, 100, -1, -1)
			}
		}
		clearFramebuffer()
		wantStyle := plainLine(x0, y0, x1, y1, 1, style)
		want := screenPixels()
		clearFramebuffer()
		gotStyle := styledLine(x0, y0, x1, y1, 1, style)
		if gotStyle != wantStyle || screenPixels() != want {
			t.Fatalf("line (%d,%d)-(%d,%d) style %04X differs; pattern after it %04X, want %04X", x0, y0, x1, y1, style, gotStyle, wantStyle)
		}
	}
}

// hugeEllipse draws what Circle draws for a radius that is not huge.
func TestHugeEllipse(t *testing.T) {
	defer ScreenMode(0)
	for _, tc := range []struct{ x, y, r, start, end, aspect float64 }{
		{160, 100, 90, 0, 0, 1},
		{160, 5100, 5000, 0, 0, 1},
		{-3000, -3000, 4400, 0, 0, 1},
		{20160, 100, 20000, 0, 0, 1},
		{160, 100, 90, 1, 4, 1},
		{160, 100, 90, 5, 1, 1},
		{160, 100, 90, 0, 0, 0.5},
		{160, 100, 90, 0, 0, 2},
	} {
		ScreenMode(13)
		Circle(tc.x, tc.y, tc.r, 1, tc.start, tc.end, tc.aspect)
		want := screenPixels()
		clearFramebuffer()
		end := tc.end
		if end <= tc.start {
			end += 2 * math.Pi
		}
		rx, ry := tc.r, tc.r*tc.aspect
		if tc.aspect > 1 {
			rx, ry = tc.r/tc.aspect, tc.r
		}
		hugeEllipse(int(tc.x), int(tc.y), rx, ry, tc.start, end, 1)
		got := screenPixels()
		// near reports whether picture has a point at most dist pixels from point i.
		near := func(picture string, i, dist int) bool {
			for y := i/320 - dist; y <= i/320+dist; y++ {
				for x := i%320 - dist; x <= i%320+dist; x++ {
					if x >= 0 && x < 320 && y >= 0 && y < 200 && picture[y*320+x] != 0 {
						return true
					}
				}
			}
			return false
		}
		// Circle steps along an arc or an ellipse, and draws some corners twice as wide.
		dist := 1
		if tc.start == 0 && tc.end == 0 && tc.aspect == 1 {
			dist = 0
		}
		drawn := 0
		for i := range want {
			if want[i] != 0 {
				drawn++
			}
			if want[i] != 0 && !near(got, i, dist) || got[i] != 0 && !near(want, i, dist) {
				t.Errorf("%+v: the pixel (%d,%d) is %d, want %d", tc, i%320, i/320, got[i], want[i])
				break
			}
		}
		if drawn == 0 {
			t.Errorf("%+v is not on the screen", tc)
		}
	}
}

// The window waits for gfxMu while a statement draws.
func TestHugeCoordinates(t *testing.T) {
	defer ScreenMode(0)
	const style = 0xAAAA
	for _, tc := range []struct {
		name       string
		draw       func()
		x, y       float64
		wantColour float64
	}{
		{"circle", func() { Circle(0, 0, 1e9, 1, 0, 0, 1) }, 0, 0, 0},
		{"circle_visible", func() { Circle(1e9+100, 50, 1e9, 1, 0, 0, 1) }, 100, 50, 1},
		{"circle_visible_bottom", func() { Circle(50, 1e9+100, 1e9, 1, 0, 0, 1) }, 60, 100, 1},
		{"circle_too_large", func() { Circle(0, 0, 1e300, 1, 0, 0, 1) }, 0, 0, 0},
		{"ellipse", func() { Circle(100, 50, 1e9, 1, 0, 0, 1e-8) }, 100, 40, 1},
		{"arc", func() { Circle(1e9+100, 50, 1e9, 1, 3, 4, 1) }, 100, 50, 1},
		{"arc_other_side", func() { Circle(1e9+100, 50, 1e9, 1, 1, 3, 1) }, 100, 50, 0},
		{"arc_to_centre", func() { Circle(100, 50, 1e9, 1, -1e-12, -1, 1) }, 300, 50, 1},
		{"line", func() { DrawLine(0, 0, 1e9, 1e9, 1, "", style) }, 100, 100, 1},
		{"line_pattern", func() { DrawLine(0, 0, 1e9, 1e9, 1, "", style) }, 101, 101, 0},
		{"line_through", func() { DrawLine(-1e9, 50, 1e9, 50, 1, "", style) }, 100, 50, 1},
		{"line_too_large", func() { DrawLine(0, 50, 1e300, 50, 1, "") }, 100, 50, 1},
		{"box", func() { DrawLine(10, 10, 1e9, 1e9, 1, "B", style) }, 10, 10, 1},
		{"box_filled", func() { DrawLine(10, 10, 1e9, 1e9, 1, "BF") }, 100, 100, 1},
		{"draw", func() { Draw("C1BM10,10R999999999") }, 300, 10, 1},
	} {
		ScreenMode(13)
		start := time.Now()
		tc.draw()
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s takes %v", tc.name, d)
		}
		if got := Point(tc.x, tc.y); got != tc.wantColour {
			t.Errorf("%s: the pixel (%v,%v) is %v, want %v", tc.name, tc.x, tc.y, got, tc.wantColour)
		}
	}
}
