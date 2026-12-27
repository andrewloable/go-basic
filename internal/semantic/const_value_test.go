package semantic

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Each constant is calculated once: a chain does not double the time per line.
func TestConstChain(t *testing.T) {
	var b strings.Builder
	b.WriteString("CONST A0 = 1\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&b, "CONST A%d = A%d + A%d\n", i, i-1, i-1)
	}
	for _, tc := range []struct{ last, want string }{
		{"X = A60\n", ""},
		{"X = A60 * A60 * A60\n", "62:"}, // 2^180 is too large for a SINGLE
	} {
		done := make(chan []string, 1)
		go func() { done <- checkSource(b.String() + tc.last) }()
		select {
		case errs := <-done:
			if got := strings.Join(errs, "\n"); tc.want == "" && got != "" || !strings.HasPrefix(got, tc.want) {
				t.Errorf("%s: errors %q, want %q", tc.last, got, tc.want)
			}
		case <-time.After(time.Second):
			t.Fatal("the check does not end")
		}
	}
}

func TestConstUsesItself(t *testing.T) {
	const want = "the constant A uses itself"
	for _, tc := range []struct{ name, src, want string }{
		{"sum", "CONST A = A + A\nX = A", "1:1: " + want},
		{"not_used", "CONST A = A", "1:1: " + want},
		{"string", "CONST A$ = A$ + \"x\"\nPRINT A$", "1:1: the constant A uses itself"},
		{"two", "CONST A = B - B\nCONST B = A * A\nX = B", "1:1: " + want},
		{"in_sub", "SUB S\nCONST A = A + 1\nX = A\nEND SUB", "2:1: " + want},
		{"main_from_sub", "CONST A = B\nCONST B = A\nSUB S\nX = A\nEND SUB", "1:1: " + want},
		{"hides_main", "CONST A = 1\nSUB S\nCONST A = A + 1\nX = A\nEND SUB", ""},
	} {
		if got := strings.Join(checkSource(tc.src), "\n"); got != tc.want {
			t.Errorf("%s: errors %q, want %q", tc.name, got, tc.want)
		}
	}
}
