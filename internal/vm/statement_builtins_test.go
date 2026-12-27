package vm

import (
	"strings"
	"testing"
	"time"
)

func TestMidAssign(t *testing.T) {
	out := compileAndRun(t, `A$ = "hello"
MID$(A$, 1, 1) = "J"
PRINT A$
A$ = "abcdef"
MID$(A$, 3) = "XYZW123"
PRINT A$
DIM B$(3)
B$(2) = "xyz"
MID$(B$(2), 2, 1) = "-"
PRINT B$(2)
`)
	if got := strings.Join(strings.Fields(out), " "); got != "Jello abXYZW x-z" {
		t.Errorf("got %q", got)
	}
}

func TestMidAssignBadPosition(t *testing.T) {
	if err := NewVM(mustParse(t, "A$ = \"abc\"\nMID$(A$, 9) = \"x\"\n")).Run(); err == nil {
		t.Error("no error for a position after the end of the string")
	}
}

func TestDelayWaits(t *testing.T) {
	start := time.Now()
	compileAndRun(t, "DELAY 0.1\nSLEEP 0.1\n")
	if d := time.Since(start); d < 200*time.Millisecond {
		t.Errorf("DELAY and SLEEP took %v, want at least 200ms", d)
	}
}
