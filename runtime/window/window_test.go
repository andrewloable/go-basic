package window

import (
	"os"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	rt "github.com/andrewloable/go-basic/runtime"
)

// The program runs with the methods that Ebitengine calls, in a loop instead of
// a window. The drawing is on an image that is never shown.
func TestProgramInWindow(t *testing.T) {
	rt.GraphicsHeadless = false
	exit = func(int) {}
	defer func() { exit = os.Exit }()
	defer func() { rt.GraphicsHeadless = true }()
	defer rt.RegisterWindow(run)
	var sizes [][2]int
	var err error
	rt.RegisterWindow(func(width, height, mode int) error {
		g := &graphicsWindow{width: width, height: height}
		img := ebiten.NewImage(640, 400)
		for err == nil {
			g.Draw(img)
			w, h := g.Layout(1, 1)
			if n := len(sizes); n == 0 || sizes[n-1] != [2]int{w, h} {
				sizes = append(sizes, [2]int{w, h})
			}
			err = g.Update()
			time.Sleep(time.Millisecond)
		}
		return nil
	})
	key := ""
	rt.RunMain(func() {
		rt.ScreenMode(9)
		rt.Pset(1, 1, 3)
		time.Sleep(50 * time.Millisecond)
		rt.WindowKey("\x00\x48")
		key = rt.Inkey()
		rt.ScreenMode(0)
		time.Sleep(50 * time.Millisecond)
		rt.ScreenMode(13)
		time.Sleep(50 * time.Millisecond)
	})
	if err != ebiten.Termination {
		t.Errorf("the window ended with %v", err)
	}
	if key != "\x00\x48" {
		t.Errorf("INKEY$ = %q, want the up arrow", key)
	}
	want := [][2]int{{640, 350}, {640, 400}, {320, 200}}
	if len(sizes) != len(want) || sizes[0] != want[0] || sizes[1] != want[1] || sizes[2] != want[2] {
		t.Errorf("sizes %v, want %v", sizes, want)
	}
}
