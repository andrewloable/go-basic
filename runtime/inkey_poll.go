package runtime

import (
	"slices"
	"sync"
	"unicode/utf8"
)

// termMu protects the saved state of the terminal: the main thread restores it
// when the user closes the window, while the BASIC program may still run.
var termMu sync.Mutex

// Inkey returns the next key without waiting for one, or "" (BASIC's INKEY$).
// pollKey is the platform version. When no key is waiting, Inkey pauses for a
// moment, so that a loop such as DO: LOOP UNTIL INKEY$ <> "" does not use a
// whole processor core.
func Inkey() string {
	k := pollKey()
	if k == "" {
		LoopYield()
	}
	return keyChar(k)
}

// keyChar returns the one byte of code page 437 for a key that is a single
// character in UTF-8, or "?" if the code page does not have it. It returns all
// other keys unchanged.
func keyChar(key string) string {
	r, size := utf8.DecodeRuneInString(key)
	if size < 2 || size != len(key) {
		return key
	}
	if i := slices.Index(cp437, r); i >= 0 {
		return string([]byte{byte(128 + i)})
	}
	return "?"
}
