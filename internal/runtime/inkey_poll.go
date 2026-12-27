package runtime

import "sync"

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
	return k
}
