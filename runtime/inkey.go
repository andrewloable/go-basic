//go:build linux || darwin

package runtime

import (
	"bufio"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

// termState stores the original terminal attributes so they can be restored.
var termState *syscall.Termios
var termRaw bool     // protected by termMu, as termState
var termSignals bool // Ctrl-C ends the program
var termStale bool   // the shell changed the mode while the program was in the background

// afterStop makes the terminal raw again when the user continues the program after
// Ctrl-Z: the shell has changed the mode.
var afterStop = sync.OnceFunc(func() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGCONT)
	go func() {
		for range c {
			termMu.Lock()
			if termRaw {
				if termStale = !inForeground(); !termStale { // after bg a change would stop the program
					setRaw()
				}
			}
			termMu.Unlock()
		}
	}()
})

// initRawTerminal switches stdin to raw mode (no echo, no line buffering).
// Returns false if stdin is not a terminal or if raw mode setup fails.
func initRawTerminal() bool {
	termMu.Lock()
	defer termMu.Unlock()
	if termRaw {
		if termStale && inForeground() { // fg of a running program sends no signal
			setRaw()
			termStale = false
		}
		return true
	}
	var t syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		ioctlGetTermios,
		uintptr(unsafe.Pointer(&t))); errno != 0 {
		return false // not a terminal
	}
	termState = &t
	if !setRaw() {
		termState = nil
		return false
	}
	termRaw = true
	afterStop()
	return true
}

// setRaw makes the terminal raw: no echo, no lines, reads do not wait. termSignals tells
// if Ctrl-C is a signal. termState has the normal mode.
func setRaw() bool {
	t := *termState
	t.Iflag &^= syscall.BRKINT | syscall.ICRNL | syscall.INPCK | syscall.ISTRIP | syscall.IXON
	t.Cflag |= syscall.CS8
	t.Lflag &^= syscall.ECHO | syscall.ICANON | syscall.IEXTEN
	t.Lflag |= syscall.ISIG // Ctrl-\ always ends the program
	if !termSignals {
		t.Cc[syscall.VINTR], t.Cc[syscall.VSUSP] = noKey, noKey
	}
	t.Cc[syscall.VMIN] = 0
	t.Cc[syscall.VTIME] = 0

	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), ioctlSetTermios, uintptr(unsafe.Pointer(&t)))
	return errno == 0
}

// terminalGone reports whether the terminal of the keyboard was closed.
func terminalGone() bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), ioctlGetTermios, uintptr(unsafe.Pointer(&t)))
	if errno != 0 {
		return true
	}
	_, err := syscall.Write(int(os.Stdin.Fd()), nil) // macOS shows it only here
	return err == syscall.EIO
}

// inForeground reports whether the program may use the terminal, unlike after bg.
func inForeground() bool {
	var group int32
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), syscall.TIOCGPGRP, uintptr(unsafe.Pointer(&group)))
	return errno != 0 || int(group) == syscall.Getpgrp()
}

// openKeyboard prepares stdin for pollKey. It returns false if stdin is not a
// terminal.
func openKeyboard() bool { return initRawTerminal() }

// RestoreTerminal restores the original terminal settings. Call this on program
// exit or when done using INKEY$. It is safe to call if raw mode was never set. In the
// background it does nothing: the terminal belongs to the shell.
func RestoreTerminal() {
	termMu.Lock()
	defer termMu.Unlock()
	if !termRaw || termState == nil || !inForeground() {
		return
	}
	syscall.Syscall(syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		ioctlSetTermios,
		uintptr(unsafe.Pointer(termState)))
	termRaw, termSignals, termStale = false, false, false
	termState = nil
}

// pollKey returns the next character from stdin without waiting. Returns "" if no
// key is available. Special keys (arrows, function keys, etc.) return a two-byte
// string matching QBasic scan-code convention: chr(0) + chr(scanCode).
//
// On first call it switches stdin to raw mode. If stdin is not a tty (piped),
// it always returns "".
func pollKey() string {
	// When the Ebitengine graphics window is active, read keys from it
	// instead of the terminal.
	if IsGraphicsMode() {
		return InkeyFromGraphics()
	}

	if !initRawTerminal() {
		return "" // not a terminal — degrade gracefully
	}
	catchInterrupt() // for Ctrl-\
	keySignals(false)

	return bufferedKey()
}

// bufferedKey takes one key from the buffer of stdin, which a read in raw mode fills
// without waiting. The other keys stay there for the next INKEY$ or INPUT.
func bufferedKey() string {
	b, err := stdin.Peek(1)
	if err != nil {
		return ""
	}
	key, n := string(b), 1
	switch b[0] {
	case '\n':
		key = "\r"
	case 127: // DEL, the Backspace key
		key = "\x08"
	default:
		// A character of a UTF-8 terminal, which Inkey makes one byte.
		for i := 2; i <= utf8.UTFMax && b[0] >= utf8.RuneSelf; i++ {
			if b, err = stdin.Peek(i); err != nil {
				break
			}
			if utf8.Valid(b) {
				key, n = string(b), i
				break
			}
		}
	case 27:
		n = escapeLength()
		b, _ = stdin.Peek(n)
		key = parseEscapeSequence(b[1:])
	}
	_, _ = stdin.Discard(n)
	return key
}

// escapeLength returns the length of the escape sequence at the start of the
// buffer, or 1 if there is only the Esc key.
func escapeLength() int {
	for n := 2; ; n++ {
		b, err := stdin.Peek(n)
		if err != nil {
			return 1
		}
		switch c := b[n-1]; {
		case n == 2:
			if c != '[' && c != 'O' {
				return 1
			}
		case b[1] == 'O': // ESC O A
			if strings.IndexByte("ABCDFHPQRS", c) < 0 {
				return 1
			}
			return n
		case n == 3 && c == '[': // ESC [ [ A, a function key of the Linux console
		case c >= '@' && c <= '~':
			return n
		case c < ' ' || c > '~':
			return 1
		}
	}
}

// lineKey returns the next key for INPUT, as pollKey. Ctrl-C ends the program there.
func lineKey() string {
	key := bufferedKey()
	if key == "" {
		time.Sleep(5 * time.Millisecond)
	}
	return key
}

// openLine prepares the terminal for lineKey. It returns false if stdin is not a
// terminal.
func openLine() bool {
	if !initRawTerminal() {
		return false
	}
	catchInterrupt() // else Ctrl-C would leave the terminal without echo
	keySignals(true)
	return true
}

// keySignals switches between Ctrl-C as a key for INKEY$ and Ctrl-C as the end of
// the program, while the terminal is in raw mode. It stays in raw mode between two
// statements that read keys, so that it does not show the keys typed meanwhile.
func keySignals(on bool) {
	termMu.Lock()
	defer termMu.Unlock()
	if !termRaw || on == termSignals {
		return
	}
	termSignals = on
	setRaw()
}

// newKey returns a function that reports whether a key came after the call of
// newKey. The key stays in the buffer.
func newKey() func() bool {
	n := 0
	for { // the keys that are there already
		if _, err := stdin.Peek(n + 1); err != nil {
			break
		}
		n = stdin.Buffered()
	}
	return func() bool {
		_, err := stdin.Peek(n + 1)
		return err == nil || err == bufio.ErrBufferFull
	}
}

// Scan codes of the special keys: alone or with Shift, with Ctrl. They are
// those of the graphics window.
var cursorKeys = map[string][2]byte{
	"A": {72, 0},   // Up
	"B": {80, 0},   // Down
	"C": {77, 116}, // Right
	"D": {75, 115}, // Left
	"H": {71, 119}, // Home
	"F": {79, 117}, // End
	"2": {82, 0},   // Insert
	"3": {83, 0},   // Delete
	"5": {73, 132}, // PgUp
	"6": {81, 118}, // PgDn
}

// functionKeys has the numbers of F1 to F12.
var functionKeys = map[string]byte{
	"P": 1, "Q": 2, "R": 3, "S": 4,
	"[A": 1, "[B": 2, "[C": 3, "[D": 4, "[E": 5, // Linux console
	"11": 1, "12": 2, "13": 3, "14": 4, "15": 5, "17": 6, "18": 7, "19": 8, "20": 9, "21": 10, "23": 11, "24": 12,
}

// parseEscapeSequence returns the key of an escape sequence, without its ESC, in the
// form of INKEY$: chr(0) + chr(scanCode). It returns "" for an unknown one.
func parseEscapeSequence(seq []byte) string {
	if len(seq) == 0 {
		return "\x1b" // the Esc key
	}
	name, modifier := string(seq[1:]), 0
	if name == "Z" {
		return "\x00\x0F" // Shift+Tab
	}
	end := name[len(name)-1:] // ESC [ number ; modifier ~ or ESC [ 1 ; modifier letter
	if number, m, ok := strings.Cut(name[:len(name)-1], ";"); ok {
		n, _ := strconv.Atoi(m)
		modifier = n - 1 // 1 Shift, 2 Alt, 4 Ctrl
		name = number + end
		if end != "~" {
			name = end
		}
	}
	name = strings.TrimSuffix(name, "~")
	switch name { // other terminals
	case "1", "7":
		name = "H"
	case "4", "8":
		name = "F"
	}
	column := 0
	switch {
	case modifier&2 != 0:
		column = 3
	case modifier&4 != 0:
		column = 2
	case modifier&1 != 0:
		column = 1
	}
	code := byte(0)
	if n := functionKeys[name]; n > 10 {
		code = 133 + n - 11 + 2*byte(column)
	} else if n > 0 {
		code = []byte{59, 84, 94, 104}[column] + n - 1
	} else if codes, ok := cursorKeys[name]; ok {
		code = append(codes[:], 0)[max(column-1, 0)]
	}
	if code == 0 {
		return ""
	}
	return "\x00" + string([]byte{code})
}
