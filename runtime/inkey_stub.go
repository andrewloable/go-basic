//go:build !linux && !darwin && !windows

package runtime

// pollKey returns the next character from the keyboard buffer without waiting.
// Returns empty string if no key is available. This stub is used on platforms
// where raw terminal I/O is not implemented.
func pollKey() string {
	// When the Ebitengine graphics window is active, read keys from it.
	if IsGraphicsMode() {
		return InkeyFromGraphics()
	}
	return ""
}

// openKeyboard returns false: there is no terminal input on this platform.
func openKeyboard() bool { return false }

func openLine() bool      { return false }
func terminalGone() bool  { return false }
func keySignals(bool)     {}
func lineKey() string     { return "" }
func newKey() func() bool { return func() bool { return true } }

// RestoreTerminal is a no-op on unsupported platforms.
func RestoreTerminal() {}
