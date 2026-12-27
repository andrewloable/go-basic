// Package window shows the BASIC screen in a window and reads its keyboard. It
// is the only package that uses Ebitengine.
//
// The generated code of a program that uses graphics imports it for its side
// effect: it registers the window with the runtime.
package window

import (
	"fmt"
	"os"
	"runtime"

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
	return ebiten.RunGame(&graphicsWindow{width: width, height: height, typed: make(map[ebiten.Key]bool)})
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
	shown  *ebiten.Image       // the image that has the last picture, or nil
	ended  bool                // the title tells that the program has ended
	typed  map[ebiten.Key]bool // the keys of the keypad that typed a digit when they went down
}

// keyCodes holds what INKEY$ returns for a key alone and with Shift, Ctrl and Alt: a
// character, or CHR$(0) and a scan code.
// An empty string: as alone.
var keyCodes = map[ebiten.Key][4]string{
	ebiten.KeyUp:          {"\x00\x48"},
	ebiten.KeyDown:        {"\x00\x50"},
	ebiten.KeyRight:       {"\x00\x4D", "", "\x00\x74"},
	ebiten.KeyLeft:        {"\x00\x4B", "", "\x00\x73"},
	ebiten.KeyHome:        {"\x00\x47", "", "\x00\x77"},
	ebiten.KeyEnd:         {"\x00\x4F", "", "\x00\x75"},
	ebiten.KeyPageUp:      {"\x00\x49", "", "\x00\x84"},
	ebiten.KeyPageDown:    {"\x00\x51", "", "\x00\x76"},
	ebiten.KeyInsert:      {"\x00\x52"},
	ebiten.KeyDelete:      {"\x00\x53"},
	ebiten.KeyF11:         {"\x00\x85", "\x00\x87", "\x00\x89", "\x00\x8B"},
	ebiten.KeyF12:         {"\x00\x86", "\x00\x88", "\x00\x8A", "\x00\x8C"},
	ebiten.KeyTab:         {"\t", "\x00\x0F"},
	ebiten.KeyEnter:       {"\r", "", "\n"},
	ebiten.KeyNumpadEnter: {"\r", "", "\n"},
	ebiten.KeyBackspace:   {"\x08", "", "\x7f"},
	ebiten.KeyEscape:      {"\x1b"},
	ebiten.KeySpace:       {"", "", " "},
	ebiten.KeyMinus:       {2: "\x1f", 3: "\x00\x82"},
	ebiten.KeyEqual:       {3: "\x00\x83"},
	ebiten.KeyBracketLeft: {2: "\x1b"}, ebiten.KeyBackslash: {2: "\x1c"}, ebiten.KeyBracketRight: {2: "\x1d"},
}

// keypad holds the keys that the keypad stands for without NumLock: they count only if
// the key does not type a character.
var keypad = map[ebiten.Key]ebiten.Key{
	ebiten.KeyNumpad7: ebiten.KeyHome, ebiten.KeyNumpad8: ebiten.KeyUp, ebiten.KeyNumpad9: ebiten.KeyPageUp,
	ebiten.KeyNumpad4: ebiten.KeyLeft, ebiten.KeyNumpad6: ebiten.KeyRight,
	ebiten.KeyNumpad1: ebiten.KeyEnd, ebiten.KeyNumpad2: ebiten.KeyDown, ebiten.KeyNumpad3: ebiten.KeyPageDown,
	ebiten.KeyNumpad0: ebiten.KeyInsert, ebiten.KeyNumpadDecimal: ebiten.KeyDelete,
}

// scan returns the string of INKEY$ for a scan code.
func scan(code byte) string { return string([]byte{0, code}) }

func init() {
	for i := range 10 {
		n := byte(i)
		keyCodes[ebiten.KeyF1+ebiten.Key(i)] = [4]string{scan(0x3B + n), scan(0x54 + n), scan(0x5E + n), scan(0x68 + n)}
		keyCodes[ebiten.KeyDigit0+ebiten.Key((i+1)%10)] = [4]string{3: scan(0x78 + n)} // Alt+1 to Alt+0
	}
	keyCodes[ebiten.KeyDigit2] = [4]string{2: scan(3), 3: scan(0x79)}
	keyCodes[ebiten.KeyDigit6] = [4]string{2: "\x1e", 3: scan(0x7D)}
	for row, keys := range map[byte]string{0x10: "QWERTYUIOP", 0x1E: "ASDFGHJKL", 0x2C: "ZXCVBNM"} {
		for i, c := range []byte(keys) {
			keyCodes[ebiten.KeyA+ebiten.Key(c-'A')] = [4]string{2: string(rune(c - '@')), 3: scan(row + byte(i))}
		}
	}
}

// keyCode returns what INKEY$ returns for a key, or "" if that is the character that the
// key types, or nothing. name is the letter on the key.
func keyCode(key ebiten.Key, name string, shift, ctrl, alt bool) string {
	codes := keyCodes[key]
	switch {
	case alt:
		if codes[3] != "" {
			return codes[3]
		}
	case ctrl:
		if len(name) == 1 && name[0] >= 'a' && name[0] <= 'z' {
			return string(rune(name[0] - '`')) // the keyboard can have another layout
		}
		if codes[2] != "" {
			return codes[2]
		}
	case shift:
		if codes[1] != "" {
			return codes[1]
		}
	}
	return codes[0]
}

// repeats reports whether a key that has been down for so many ticks of 1/60 s counts as
// pressed again: after half a second, 15 times per second.
func repeats(ticks int) bool { return ticks == 1 || ticks >= 30 && ticks%4 == 2 }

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
	shift, ctrl := ebiten.IsKeyPressed(ebiten.KeyShift), ebiten.IsKeyPressed(ebiten.KeyControl)
	// Right Alt, and Option on a Mac, type characters such as @ and [.
	alt := ebiten.IsKeyPressed(ebiten.KeyAltLeft) && !ctrl && runtime.GOOS != "darwin"
	if ctrl && ebiten.IsKeyPressed(ebiten.KeyAlt) {
		ctrl = false // AltGr
	}
	chars := ebiten.AppendInputChars(nil)
	if !alt && !ctrl {
		for _, r := range chars {
			rt.WindowKey(string(r))
		}
	}
	for _, key := range inpututil.AppendPressedKeys(nil) {
		held := inpututil.KeyPressDuration(key)
		if !repeats(held) {
			continue
		}
		code := keyCode(key, ebiten.KeyName(key), shift, ctrl, alt)
		if pad, ok := keypad[key]; ok {
			if held == 1 {
				g.typed[key] = len(chars) > 0
			}
			if !g.typed[key] {
				code = keyCode(pad, "", shift, ctrl, alt)
			}
		}
		if code != "" {
			rt.WindowKey(code)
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
