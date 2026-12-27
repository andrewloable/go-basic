package runtime

import (
	"strings"
	"testing"
)

func TestShellQuotes(t *testing.T) {
	if got, want := shellLine(`C:\cmd.exe`, `dir "a b"`), `"C:\cmd.exe" /S /C "dir "a b""`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	out, err := shellCommand(`echo "a b"`).Output()
	if got := strings.TrimSpace(string(out)); err != nil || got != `"a b"` {
		t.Errorf("got %s (err %v), want \"a b\"", got, err)
	}
}
