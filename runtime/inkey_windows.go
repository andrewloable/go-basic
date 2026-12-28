//go:build windows

package runtime

import (
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32              = syscall.NewLazyDLL("kernel32.dll")
	procGetStdHandle      = kernel32.NewProc("GetStdHandle")
	procGetConsoleMode    = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode    = kernel32.NewProc("SetConsoleMode")
	procGetNumberOfEvents = kernel32.NewProc("GetNumberOfConsoleInputEvents")
	procReadConsoleInputW = kernel32.NewProc("ReadConsoleInputW")

	stdinHandle  syscall.Handle
	origConsMode uint32
	consoleSetup bool
)

const (
	stdInputHandle = ^uintptr(0) - 10 + 1 // STD_INPUT_HANDLE = -10

	enableProcessedInput = 0x0001
	enableLineInput      = 0x0002
	enableEchoInput      = 0x0004
	enableWindowInput    = 0x0008

	keyEventType = 0x0001
)

// inputRecord matches the Windows INPUT_RECORD structure (KEY_EVENT_RECORD variant).
type inputRecord struct {
	EventType uint16
	_         [2]byte // padding
	// KEY_EVENT_RECORD fields:
	KeyDown         int32
	RepeatCount     uint16
	VirtualKeyCode  uint16
	VirtualScanCode uint16
	UnicodeChar     uint16
	ControlKeyState uint32
}

// initConsole switches stdin to raw mode for non-blocking key reads.
func initConsole() bool {
	termMu.Lock()
	defer termMu.Unlock()
	if consoleSetup {
		return true
	}
	h, _, _ := procGetStdHandle.Call(stdInputHandle)
	if h == 0 || h == ^uintptr(0) {
		return false
	}
	stdinHandle = syscall.Handle(h)

	r, _, _ := procGetConsoleMode.Call(uintptr(stdinHandle), uintptr(unsafe.Pointer(&origConsMode)))
	if r == 0 {
		return false
	}

	// Disable line input and echo; keep processed input for Ctrl+C.
	newMode := origConsMode &^ (enableLineInput | enableEchoInput)
	r, _, _ = procSetConsoleMode.Call(uintptr(stdinHandle), uintptr(newMode))
	if r == 0 {
		return false
	}
	consoleSetup = true
	return true
}

// openKeyboard prepares stdin for pollKey. It returns false if stdin is not a
// console.
func openKeyboard() bool { return initConsole() }

// openLine prepares the console for lineKey. It returns false if stdin is not a
// console.
func openLine() bool {
	catchInterrupt() // else Ctrl-C would leave the console without echo
	return initConsole()
}

func terminalGone() bool { return false }

// init makes the console execute the codes of COLOR, LOCATE and CLS. Windows Terminal
// always does; the older console shows them as text otherwise.
func init() {
	const enableVirtualTerminalProcessing = 0x0004
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0) // os.Stdout can be a file
	if err != nil {
		return
	}
	defer out.Close()
	var mode uint32
	if syscall.GetConsoleMode(syscall.Handle(out.Fd()), &mode) == nil {
		_, _, _ = procSetConsoleMode.Call(out.Fd(), uintptr(mode|enableVirtualTerminalProcessing))
	}
}

// keySignals does nothing: Ctrl-C always ends the program.
func keySignals(bool) {}

// waiting has the keys that SLEEP has seen.
var waiting []string

// lineKey returns the next key for INPUT, or "" after a short pause.
func lineKey() string {
	key := bufferedKey()
	if key == "" {
		time.Sleep(5 * time.Millisecond)
	}
	return key
}

func bufferedKey() string {
	if len(waiting) > 0 {
		key := waiting[0]
		waiting = waiting[1:]
		return key
	}
	return nextKey(readConsoleEvent)
}

// newKey returns a function that reports whether a key came after the call of
// newKey. The key stays in the buffer.
func newKey() func() bool {
	more := func() bool {
		key := nextKey(readConsoleEvent)
		if key != "" {
			waiting = append(waiting, key)
		}
		return key != ""
	}
	for more() {
	}
	return more
}

// RestoreTerminal restores the original console mode.
func RestoreTerminal() {
	termMu.Lock()
	defer termMu.Unlock()
	if !consoleSetup {
		return
	}
	procSetConsoleMode.Call(uintptr(stdinHandle), uintptr(origConsMode))
	consoleSetup = false
}

// pollKey returns the next character from the keyboard buffer without waiting.
// Returns "" if no key is available.
func pollKey() string {
	// When the Ebitengine graphics window is active, read keys from it.
	if IsGraphicsMode() {
		return InkeyFromGraphics()
	}

	if !initConsole() {
		return ""
	}

	return bufferedKey()
}

// readConsoleEvent removes the oldest event from the console input buffer. ok is
// false if there is none; it does not wait.
func readConsoleEvent() (rec inputRecord, ok bool) {
	var numEvents uint32
	r, _, _ := procGetNumberOfEvents.Call(
		uintptr(stdinHandle),
		uintptr(unsafe.Pointer(&numEvents)),
	)
	if r == 0 || numEvents == 0 {
		return rec, false
	}
	var numRead uint32
	r, _, _ = procReadConsoleInputW.Call(
		uintptr(stdinHandle),
		uintptr(unsafe.Pointer(&rec)),
		1,
		uintptr(unsafe.Pointer(&numRead)),
	)
	return rec, r != 0 && numRead != 0
}

// nextKey reads events until one is a key for INKEY$, or until there are no more.
// It skips the others: mouse, focus, key-up, and keys such as Shift.
func nextKey(read func() (inputRecord, bool)) string {
	for {
		rec, ok := read()
		if !ok {
			return ""
		}
		if key := eventKey(rec); key != "" {
			return key
		}
	}
}

// eventKey returns the key of a key-down event in the form of INKEY$, or "" for
// another event and for a key that INKEY$ does not report.
func eventKey(rec inputRecord) string {
	if rec.EventType != keyEventType || rec.KeyDown == 0 {
		return ""
	}

	const (
		rightAlt, leftAlt = 0x01, 0x02
		ctrlKeys          = 0x04 | 0x08
		shiftKey          = 0x10
	)
	scan := byte(rec.VirtualScanCode)
	column := byte(0) // as in parseEscapeSequence and the window: alone, Shift, Ctrl, Alt
	switch state := rec.ControlKeyState; {
	case state&(rightAlt|leftAlt) != 0 && state&ctrlKeys == 0: // AltGr is Ctrl+Alt
		column = 3
	case state&ctrlKeys != 0:
		column = 2
	case state&shiftKey != 0:
		column = 1
	}
	code := byte(0)
	switch {
	case column == 1 && scan == 0x0F: // Shift+Tab
		code = scan
	case column == 2 && scan == 0x03 && rec.UnicodeChar == 0: // Ctrl+2
		return "\x00\x03"
	case column == 3 && scan >= 0x02 && scan <= 0x0D: // Alt+1 to Alt+0, - and =
		code = 0x78 + scan - 0x02
	case column == 3 && (scan >= 0x10 && scan <= 0x19 || scan >= 0x1E && scan <= 0x26 || scan >= 0x2C && scan <= 0x32):
		code = scan // Alt and a letter
	case rec.UnicodeChar != 0:
		return string(rune(rec.UnicodeChar))
	case scan >= 0x3B && scan <= 0x44: // F1 to F10
		code = []byte{0x3B, 0x54, 0x5E, 0x68}[column] + scan - 0x3B
	case scan == 0x57 || scan == 0x58: // F11, F12
		code = 0x85 + scan - 0x57 + 2*column
	case column == 2 && ctrlScan[scan] != 0:
		code = ctrlScan[scan]
	case strings.IndexByte("\x47\x48\x49\x4B\x4D\x4F\x50\x51\x52\x53", scan) >= 0: // cursor keys, Insert, Delete
		code = scan
	}
	if code == 0 {
		return ""
	}
	return "\x00" + string([]byte{code})
}

// ctrlScan holds the codes of the cursor keys with Ctrl.
var ctrlScan = map[byte]byte{0x4D: 0x74, 0x4B: 0x73, 0x47: 0x77, 0x4F: 0x75, 0x49: 0x84, 0x51: 0x76}
