//go:build windows

package runtime

import (
	"os"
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

	ch := rec.UnicodeChar
	scan := rec.VirtualScanCode

	// If a printable character was generated, return it directly.
	if ch != 0 {
		switch ch {
		case 13: // Enter
			return "\r"
		case 8: // Backspace
			return "\x08"
		case 27: // Escape
			return "\x1b"
		case 3: // Ctrl+C
			return "\x03"
		default:
			return string(rune(ch))
		}
	}

	// No printable character — map the scan code to QBasic convention.
	return mapWindowsScanCode(scan)
}

// mapWindowsScanCode maps Windows virtual scan codes to QBasic two-byte strings.
func mapWindowsScanCode(scan uint16) string {
	switch scan {
	case 0x48:
		return "\x00\x48" // Up arrow
	case 0x50:
		return "\x00\x50" // Down arrow
	case 0x4D:
		return "\x00\x4D" // Right arrow
	case 0x4B:
		return "\x00\x4B" // Left arrow
	case 0x47:
		return "\x00\x47" // Home
	case 0x4F:
		return "\x00\x4F" // End
	case 0x49:
		return "\x00\x49" // Page Up
	case 0x51:
		return "\x00\x51" // Page Down
	case 0x52:
		return "\x00\x52" // Insert
	case 0x53:
		return "\x00\x53" // Delete
	case 0x3B:
		return "\x00\x3B" // F1
	case 0x3C:
		return "\x00\x3C" // F2
	case 0x3D:
		return "\x00\x3D" // F3
	case 0x3E:
		return "\x00\x3E" // F4
	case 0x3F:
		return "\x00\x3F" // F5
	case 0x40:
		return "\x00\x40" // F6
	case 0x41:
		return "\x00\x41" // F7
	case 0x42:
		return "\x00\x42" // F8
	case 0x43:
		return "\x00\x43" // F9
	case 0x44:
		return "\x00\x44" // F10
	}
	return ""
}
