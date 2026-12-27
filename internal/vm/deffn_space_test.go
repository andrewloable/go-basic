package vm

import (
	"strings"
	"testing"
)

// "FN name" and "FNname" are the same function, also for the result.
func TestDefFnSpacedResult(t *testing.T) {
	out := compileAndRun(t, `DEF FN Foo%(N)
FN Foo% = N * 2
IF N > 10 THEN FN Foo% = 1
END DEF
PRINT FN Foo%(4)
PRINT FNFoo%(5)
PRINT FN foo%(11)
`)
	if got := strings.Join(strings.Fields(out), " "); got != "8 10 1" {
		t.Errorf("got %q, want %q", got, "8 10 1")
	}
}
