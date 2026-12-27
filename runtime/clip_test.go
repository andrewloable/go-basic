package runtime

import (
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
	if y1 <= y0 {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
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

// The window waits for gfxMu while a statement draws.
func TestLargestCoordinates(t *testing.T) {
	defer ScreenMode(0)
	for name, draw := range map[string]func(){
		"circle":     func() { Circle(32767, 50, 32667, 1, 0, 0, 1) },
		"ellipse":    func() { Circle(100, 32767, 32667, 1, 0, 0, .9999) },
		"line":       func() { DrawLine(-32768, 50, 32767, 50, 1, "") },
		"box_filled": func() { DrawLine(-32768, -32768, 32767, 32767, 1, "BF") },
		"draw":       func() { Draw("S255BM100,50C1R9999") },
	} {
		ScreenMode(13)
		start := time.Now()
		draw()
		if d := time.Since(start); d > time.Second {
			t.Errorf("%s takes %v", name, d)
		}
		if name != "ellipse" && Point(100, 50) != 1 {
			t.Errorf("%s: the pixel (100,50) is %v, want 1", name, Point(100, 50))
		}
	}
	for name, draw := range map[string]func(){
		"pset":   func() { Pset(32768, 0, 1) },
		"point":  func() { Point(0, -32769) },
		"circle": func() { Circle(0, 0, 40000, 1, 0, 0, 1) },
		"line":   func() { DrawLine(0, 0, 1e300, 0, 1, "") },
		"color":  func() { Pset(1, 1, 40000) },
	} {
		if code := raised(t, draw); code != 6 {
			t.Errorf("%s: error %d, want 6", name, code)
		}
	}
}
