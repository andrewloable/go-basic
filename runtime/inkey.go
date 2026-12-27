//go:build linux || darwin

package runtime

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"
)

// termState stores the original terminal attributes so they can be restored.
var termState *syscall.Termios
var termRaw bool // protected by termMu, as termState

// initRawTerminal switches stdin to raw mode (no echo, no line buffering).
// Returns false if stdin is not a terminal or if raw mode setup fails.
func initRawTerminal() bool {
	termMu.Lock()
	defer termMu.Unlock()
	if termRaw {
		return true
	}
	var t syscall.Termios
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		ioctlGetTermios,
		uintptr(unsafe.Pointer(&t))); errno != 0 {
		return false // not a terminal
	}
	saved := t
	termState = &saved

	// Raw mode: disable ICANON, ECHO; set VMIN=0, VTIME=0 for non-blocking read.
	t.Iflag &^= syscall.BRKINT | syscall.ICRNL | syscall.INPCK | syscall.ISTRIP | syscall.IXON
	t.Cflag |= syscall.CS8
	t.Lflag &^= syscall.ECHO | syscall.ICANON | syscall.IEXTEN | syscall.ISIG
	t.Cc[syscall.VMIN] = 0
	t.Cc[syscall.VTIME] = 0

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		ioctlSetTermios,
		uintptr(unsafe.Pointer(&t))); errno != 0 {
		termState = nil
		return false
	}
	termRaw = true
	return true
}

// openKeyboard prepares stdin for pollKey. It returns false if stdin is not a
// terminal.
func openKeyboard() bool { return initRawTerminal() }

// RestoreTerminal restores the original terminal settings. Call this on program
// exit or when done using INKEY$. It is safe to call if raw mode was never set.
func RestoreTerminal() {
	termMu.Lock()
	defer termMu.Unlock()
	if !termRaw || termState == nil {
		return
	}
	syscall.Syscall(syscall.SYS_IOCTL,
		os.Stdin.Fd(),
		ioctlSetTermios,
		uintptr(unsafe.Pointer(termState)))
	termRaw = false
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

// typedAhead returns the text that was typed while the terminal was in raw mode,
// for INPUT. entered tells if the Enter key ended it. The terminal has not shown
// this text, so typedAhead does.
func typedAhead() (line string, entered bool) {
	termMu.Lock()
	raw := termRaw
	termMu.Unlock()
	if !raw && (stdin.Buffered() == 0 || !initRawTerminal()) {
		return "", false // a pipe or a file, or nothing was read ahead
	}
	for !entered {
		key := bufferedKey()
		if key == "" {
			break
		}
		switch {
		case key == "\r" || key == "\n":
			entered = true
		case key == "\x08":
			_, size := utf8.DecodeLastRuneInString(line)
			line = line[:len(line)-size]
		case key[0] >= ' ' || key == "\t": // no special keys
			line += key
		}
	}
	if isTerminal(os.Stdout) {
		fmt.Print(line)
		if entered {
			fmt.Println()
		}
	}
	return line, entered
}

// parseEscapeSequence maps an ANSI escape sequence to a QBasic-compatible
// two-byte string (chr(0) + chr(scanCode)).
func parseEscapeSequence(seq []byte) string {
	if len(seq) == 0 {
		return "\x1b" // bare ESC
	}

	// ESC [ ...
	if seq[0] == '[' && len(seq) >= 2 {
		// Multi-byte sequences ending in '~' take priority (function/editing keys).
		if seq[len(seq)-1] == '~' {
			code := string(seq[1 : len(seq)-1])
			switch code {
			case "11", "1":
				return "\x00\x3B" // F1  = scan 59
			case "12":
				return "\x00\x3C" // F2  = scan 60
			case "13":
				return "\x00\x3D" // F3  = scan 61
			case "14":
				return "\x00\x3E" // F4  = scan 62
			case "15":
				return "\x00\x3F" // F5  = scan 63
			case "17":
				return "\x00\x40" // F6  = scan 64
			case "18":
				return "\x00\x41" // F7  = scan 65
			case "19":
				return "\x00\x42" // F8  = scan 66
			case "20":
				return "\x00\x43" // F9  = scan 67
			case "21":
				return "\x00\x44" // F10 = scan 68
			case "23":
				return "\x00\x85" // F11 = scan 133
			case "24":
				return "\x00\x86" // F12 = scan 134
			case "2":
				return "\x00\x52" // Insert  = scan 82
			case "3":
				return "\x00\x53" // Delete  = scan 83
			case "5":
				return "\x00\x49" // PgUp    = scan 73
			case "6":
				return "\x00\x51" // PgDn    = scan 81
			}
		}
		switch string(seq[1:]) { // with Ctrl
		case "1;5C":
			return "\x00\x74" // Right = scan 116
		case "1;5D":
			return "\x00\x73" // Left  = scan 115
		case "1;5H":
			return "\x00\x77" // Home  = scan 119
		case "1;5F":
			return "\x00\x75" // End   = scan 117
		case "Z":
			return "\x00\x0F" // Shift+Tab = scan 15
		}
		// Single-letter sequences (cursor keys, Home, End).
		switch seq[1] {
		case 'A':
			return "\x00\x48" // Up arrow    = scan 72
		case 'B':
			return "\x00\x50" // Down arrow  = scan 80
		case 'C':
			return "\x00\x4D" // Right arrow = scan 77
		case 'D':
			return "\x00\x4B" // Left arrow  = scan 75
		case 'H':
			return "\x00\x47" // Home        = scan 71
		case 'F':
			return "\x00\x4F" // End         = scan 79
		}
	}

	// ESC O ...  (SS3 sequences used by some terminals for arrow keys)
	if seq[0] == 'O' && len(seq) >= 2 {
		switch seq[1] {
		case 'A':
			return "\x00\x48"
		case 'B':
			return "\x00\x50"
		case 'C':
			return "\x00\x4D"
		case 'D':
			return "\x00\x4B"
		case 'P':
			return "\x00\x3B" // F1
		case 'Q':
			return "\x00\x3C" // F2
		case 'R':
			return "\x00\x3D" // F3
		case 'S':
			return "\x00\x3E" // F4
		}
	}

	return "\x1b" // unrecognised escape sequence — return bare ESC
}
