// Package window shows the BASIC screen in a window and reads its keyboard. It
// is the only package that uses Ebitengine.
//
// The generated code of a program that uses graphics imports it for its side
// effect: it registers the window with the runtime.
package window

import (
	"fmt"
	"os"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	rt "github.com/andrewloable/go-basic/runtime"
	_ "github.com/andrewloable/go-basic/runtime/window/display" // runs before Ebitengine starts
)

func init() { rt.RegisterWindow(run) }

// run opens the window and returns when the user closes it or the program ends.
func run(width, height, mode int) error {
	setWindow(width, mode)
	ebiten.SetWindowClosingHandled(true) // by Update
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	// Together with Draw, this lets Ebitengine rest while the picture does not change.
	ebiten.SetScreenClearedEveryFrame(false)
	// The normal end, ebiten.Termination, is no error here.
	return ebiten.RunGame(&graphicsWindow{width: width, height: height})
}

// setWindow sets the size and the title of the window for a SCREEN mode.
func setWindow(width, mode int) {
	w, h := width*2, width*3/2 // the shape of an old monitor, 4:3
	if m := ebiten.Monitor(); m != nil {
		if mw, mh := m.Size(); mw > 0 && mh > 100 {
			_, _, w, h = fit(min(w, mw), min(h, mh-100)) // room for the title bar
		}
	}
	ebiten.SetWindowSize(w, h)
	ebiten.SetWindowTitle(fmt.Sprintf("BASIC Graphics - SCREEN %d", mode))
}

// exit ends the process at the end of the program, or when the user closes the window.
// The window is not destroyed first: the threads of a software renderer can still
// draw on it then, and crash. Tests replace it.
var exit = os.Exit

// graphicsWindow implements ebiten.Game to render the BASIC framebuffer.
type graphicsWindow struct {
	width  int
	height int
	shown  *ebiten.Image // the image that has the last picture, or nil
	ended  bool          // the title tells that the program has ended
}

// specialKeys maps Ebitengine key codes to the strings of INKEY$: two-byte scan
// codes of QBasic, or a control character.
var specialKeys = map[ebiten.Key]string{
	ebiten.KeyUp:          "\x00\x48", // scan 72
	ebiten.KeyDown:        "\x00\x50", // scan 80
	ebiten.KeyRight:       "\x00\x4D", // scan 77
	ebiten.KeyLeft:        "\x00\x4B", // scan 75
	ebiten.KeyHome:        "\x00\x47", // scan 71
	ebiten.KeyEnd:         "\x00\x4F", // scan 79
	ebiten.KeyPageUp:      "\x00\x49", // scan 73
	ebiten.KeyPageDown:    "\x00\x51", // scan 81
	ebiten.KeyInsert:      "\x00\x52", // scan 82
	ebiten.KeyDelete:      "\x00\x53", // scan 83
	ebiten.KeyF1:          "\x00\x3B", // scan 59
	ebiten.KeyF2:          "\x00\x3C", // scan 60
	ebiten.KeyF3:          "\x00\x3D", // scan 61
	ebiten.KeyF4:          "\x00\x3E", // scan 62
	ebiten.KeyF5:          "\x00\x3F", // scan 63
	ebiten.KeyF6:          "\x00\x40", // scan 64
	ebiten.KeyF7:          "\x00\x41", // scan 65
	ebiten.KeyF8:          "\x00\x42", // scan 66
	ebiten.KeyF9:          "\x00\x43", // scan 67
	ebiten.KeyF10:         "\x00\x44", // scan 68
	ebiten.KeyEnter:       "\r",
	ebiten.KeyNumpadEnter: "\r",
	ebiten.KeyBackspace:   "\x08",
	ebiten.KeyEscape:      "\x1b",
}

func (g *graphicsWindow) Update() error {
	if rt.WindowClosing() || ebiten.IsWindowBeingClosed() {
		rt.RestoreTerminal() // the program may still run
		exit(0)
		return ebiten.Termination
	}

	// Apply a change of the SCREEN mode by the BASIC goroutine.
	if width, height, mode, ok := rt.WindowResize(); ok {
		g.width, g.height = width, height
		setWindow(width, mode)
	}

	if !g.ended && rt.WindowEnded() {
		g.ended = true
		ebiten.SetWindowTitle("Program ended - press any key")
	}

	// Capture keyboard input when in an active graphics or text mode.
	if !rt.WindowActive() {
		return nil
	}
	for _, r := range ebiten.AppendInputChars(nil) {
		rt.WindowKey(string(r))
	}
	for key, s := range specialKeys {
		if inpututil.IsKeyJustPressed(key) {
			rt.WindowKey(s)
		}
	}
	return nil
}

func (g *graphicsWindow) Draw(screen *ebiten.Image) {
	// Use the actual size of the image. Layout and the framebuffer can differ for
	// a moment when the mode changes (e.g. SCREEN 9 → SCREEN 0 → SCREEN 9).
	size := screen.Bounds().Size()
	pixels, changed := rt.WindowPixels(size.X, size.Y)
	switch {
	case pixels == nil && g.shown != nil:
		screen.Clear()
		g.shown = nil
	case pixels != nil && (changed || g.shown != screen):
		screen.WritePixels(pixels)
		g.shown = screen
	}
}

func (g *graphicsWindow) Layout(outsideWidth, outsideHeight int) (int, int) {
	if rt.IsTextMode() {
		return 640, 400 // 80×8 cols, 25×16 rows
	}
	return g.width, g.height
}
