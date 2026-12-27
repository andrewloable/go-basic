package codegen

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
	"github.com/andrewloable/go-basic/internal/semantic"
)

// The time grows with the length of the program and not with its square, as it
// did when each assignment looked through the whole program. The test compares
// two lengths, so that it does not depend on the speed of the computer: four
// times the lines take about 4 times as long, or 16 times with the square.
func TestLongProgramTime(t *testing.T) {
	for name, line := range map[string]string{
		"string": "A%d$ = B$ + \"x\"\n",
		"array":  "Q(%d) = Q(1) + 1\n",
		"call":   "X%d = F(X)\n",
	} {
		for try := 1; ; try++ { // a busy computer can disturb one try
			short, long := generateTime(t, line, 10000), generateTime(t, line, 40000)
			t.Logf("%s: %v, %v", name, short, long)
			if long <= 9*short {
				break
			}
			if try == 3 {
				t.Errorf("%s: 10,000 lines take %v, but 40,000 lines take %v", name, short, long)
				break
			}
		}
	}
}

// The time for a sum must not double with every term.
func TestLongSumTime(t *testing.T) {
	for _, term := range []string{" + A(1)", " + 1", " - B% * 2", " * LEN(C$)", " + B", " \\ 2", " AND 3", " / 2"} {
		start := time.Now()
		generateFromSource(t, "DEFINT A\nDIM A(30)\nT = A(1)"+strings.Repeat(term, 60)+"\n")
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("60 times %q: %v", term, d)
		}
	}
}

// generateTime returns the shorter time of two runs for a program with n lines.
func generateTime(t *testing.T, line string, n int) time.Duration {
	var b strings.Builder
	b.WriteString("DIM Q(50)\n")
	for i := range n {
		fmt.Fprintf(&b, line, i%50)
	}
	b.WriteString("FUNCTION F(A)\nF = A + 1\nEND FUNCTION\n")
	var best time.Duration
	for run := range 2 {
		prog := parser.New(lexer.New(b.String())).ParseProgram()
		table, errs := semantic.NewResolver(prog).Resolve()
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		start := time.Now()
		if _, err := New().Generate(prog, table); err != nil {
			t.Fatal(err)
		}
		if d := time.Since(start); run == 0 || d < best {
			best = d
		}
	}
	return best
}
