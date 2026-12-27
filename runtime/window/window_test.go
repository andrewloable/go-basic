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
		g := &graphicsWindow{width: width, height: height, typed: make(map[ebiten.Key]bool)}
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
		rt.Pset(1, 1, 3)
		time.AfterFunc(50*time.Millisecond, func() { rt.WindowKey("a") }) // the window waits for it
	})
	if !rt.WindowEnded() {
		t.Error("the program did not wait for a key at its end")
	}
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

func TestFit(t *testing.T) {
	for _, tc := range [][6]int{{1280, 960, 0, 0, 1280, 960}, {1000, 600, 100, 0, 800, 600}, {400, 1000, 0, 350, 400, 300}} {
		x, y, w, h := fit(tc[0], tc[1])
		if got := [6]int{tc[0], tc[1], x, y, w, h}; got != tc {
			t.Errorf("fit(%d, %d) = %v, want %v", tc[0], tc[1], got[2:], tc[2:])
		}
	}
}

func TestKeyCode(t *testing.T) {
	for _, tc := range []struct {
		key              ebiten.Key
		name             string
		shift, ctrl, alt bool
		want             string
	}{
		{ebiten.KeyTab, "", false, false, false, "\t"},
		{ebiten.KeyTab, "", true, false, false, "\x00\x0f"},
		{ebiten.KeyF1, "", false, false, false, "\x00\x3b"},
		{ebiten.KeyF10, "", true, false, false, "\x00\x5d"},
		{ebiten.KeyF11, "", false, false, false, "\x00\x85"},
		{ebiten.KeyLeft, "", false, true, false, "\x00\x73"},
		{ebiten.KeyLeft, "", true, false, false, "\x00\x4b"},
		{ebiten.KeyA, "a", false, true, false, "\x01"},
		{ebiten.KeyQ, "a", false, true, false, "\x01"}, // French keyboard
		{ebiten.KeyX, "x", false, false, true, "\x00\x2d"},
		{ebiten.KeyM, "m", false, false, true, "\x00\x32"},
		{ebiten.KeyDigit1, "1", false, false, true, "\x00\x78"},
		{ebiten.KeyDigit0, "0", false, false, true, "\x00\x81"},
		{ebiten.KeyX, "x", true, false, false, ""}, // types X
		{ebiten.KeyDigit1, "1", false, true, false, ""},
		{ebiten.KeyDigit2, "2", false, true, false, "\x00\x03"},
		{ebiten.KeyDigit6, "6", false, false, true, "\x00\x7d"},
		{ebiten.KeyMinus, "-", false, true, false, "\x1f"},
	} {
		if got := keyCode(tc.key, tc.name, tc.shift, tc.ctrl, tc.alt); got != tc.want {
			t.Errorf("%v shift %v ctrl %v alt %v: %q, want %q", tc.key, tc.shift, tc.ctrl, tc.alt, got, tc.want)
		}
	}
}

func TestRepeats(t *testing.T) {
	n := 0
	for tick := 1; tick <= 90; tick++ {
		if repeats(tick) {
			n++
		}
	}
	if n != 17 || !repeats(1) || repeats(2) || repeats(29) {
		t.Errorf("%d key presses in 1.5 s", n)
	}
}
