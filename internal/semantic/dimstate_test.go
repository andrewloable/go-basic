package semantic

import (
	"strings"
	"testing"
)

func wantNoErrors(t *testing.T, sources map[string]string) {
	t.Helper()
	for name, src := range sources {
		t.Run(name, func(t *testing.T) {
			if errs := resolveSource(t, src); len(errs) > 0 {
				t.Errorf("unexpected errors: %v", errs)
			}
		})
	}
}

func TestScalarAndArraySameName(t *testing.T) {
	wantNoErrors(t, map[string]string{
		"scalar first": "A = 1\nDIM A(10)\n",
		"array first":  "DIM A(10)\nDIM A\nA = 1\n",
		"both dim":     "DIM A, A(10)\n",
		"suffix":       "A$ = \"x\"\nDIM A$(10)\n",
		"erase":        "A = 1\nDIM A(10)\nERASE A\nDIM A(5)\n",
		"local array":  "SUB S\nLOCAL A\nDIM A(5)\nEND SUB\n",
	})
}

func TestDimInBothBranches(t *testing.T) {
	wantNoErrors(t, map[string]string{
		"if else":      "IF X THEN\nDIM B(3)\nELSE\nDIM B(5)\nEND IF\n",
		"elseif":       "IF X = 1 THEN\nDIM B(3)\nELSEIF X = 2 THEN\nDIM B(4)\nELSE\nDIM B(5)\nEND IF\n",
		"single line":  "IF X THEN DIM B(3) ELSE DIM B(5)\n",
		"select":       "SELECT CASE X\nCASE 1\nDIM B(3)\nCASE 2\nDIM B(4)\nCASE ELSE\nDIM B(5)\nEND SELECT\n",
		"scalar":       "IF X THEN\nDIM S AS INTEGER\nELSE\nDIM S AS INTEGER\nEND IF\n",
		"nested":       "IF X THEN\nIF Y THEN\nDIM B(1)\nELSE\nDIM B(2)\nEND IF\nELSE\nDIM B(3)\nEND IF\n",
		"erase after":  "IF X THEN\nDIM B(3)\nELSE\nDIM B(5)\nEND IF\nERASE B\nDIM B(7)\n",
		"erase inside": "DIM B(3)\nIF X THEN\nERASE B\nEND IF\nDIM B(7)\n",
	})
}

func TestDimTwiceSameLevel(t *testing.T) {
	for name, src := range map[string]string{
		"array":               "DIM A(10)\nDIM A(5)\n",
		"scalar":              "DIM A\nDIM A\n",
		"used scalar":         "A = 1\nDIM A\n",
		"array beside scalar": "A = 1\nDIM A(10)\nDIM A(5)\n",
		"same branch":         "IF X THEN\nDIM B(3)\nDIM B(4)\nELSE\nDIM B(5)\nEND IF\n",
		"before the block":    "DIM B(3)\nIF X THEN\nDIM B(4)\nEND IF\n",
		"after the block":     "IF X THEN\nDIM B(3)\nELSE\nDIM B(5)\nEND IF\nDIM B(7)\n",
		"after then only":     "IF X THEN\nDIM B(3)\nELSE\nPRINT 1\nEND IF\nDIM B(7)\n",
		"after select":        "SELECT CASE X\nCASE 1\nDIM B(3)\nEND SELECT\nDIM B(7)\n",
		"redim":               "REDIM A(10)\nDIM A(5)\n",
		"array parameter":     "SUB S(A())\nDIM A(5)\nEND SUB\n",
		"function name":       "FUNCTION F(X)\nF = X\nEND FUNCTION\nDIM F(5)\n",
	} {
		t.Run(name, func(t *testing.T) {
			errs := resolveSource(t, src)
			if len(errs) != 1 || !strings.Contains(errs[0], "duplicate DIM") {
				t.Errorf("got %v, want one duplicate DIM error", errs)
			}
		})
	}
}

func TestUndefinedComputedTargets(t *testing.T) {
	for name, stmt := range map[string]string{
		"on goto":        "ON X GOTO Here, NOPE",
		"on gosub":       "ON X GOSUB Here, NOPE",
		"restore":        "RESTORE NOPE",
		"resume":         "RESUME NOPE",
		"on error goto":  "ON ERROR GOTO NOPE",
		"gosub":          "GOSUB NOPE",
		"on event gosub": "ON TIMER(1) GOSUB NOPE",
		"nested":         "SELECT CASE X\nCASE 1\nRESTORE NOPE\nEND SELECT",
	} {
		t.Run(name, func(t *testing.T) {
			errs := resolveSource(t, "Here:\n"+stmt+"\n")
			if len(errs) != 1 || !strings.Contains(errs[0], `undefined label "NOPE"`) {
				t.Errorf("got %v, want one undefined label error for NOPE", errs)
			}
		})
	}
	t.Run("restore line number", func(t *testing.T) {
		errs := resolveSource(t, "10 DATA 1\n20 RESTORE 30\n")
		if len(errs) != 1 || !strings.Contains(errs[0], `undefined label "30"`) {
			t.Errorf("got %v, want one undefined label error for 30", errs)
		}
	})
}

func TestDefinedTargets(t *testing.T) {
	const labels = "\nHere:\nPRINT 1\n20 PRINT 2\n"
	wantNoErrors(t, map[string]string{
		"on goto":        "ON X GOTO here, 20" + labels,
		"on gosub":       "ON X GOSUB HERE, 20" + labels,
		"restore":        "RESTORE Here" + labels,
		"restore line":   "RESTORE 20" + labels,
		"restore bare":   "RESTORE" + labels,
		"resume":         "RESUME Here" + labels,
		"resume line":    "RESUME 20" + labels,
		"resume next":    "RESUME NEXT" + labels,
		"resume bare":    "RESUME" + labels,
		"on error goto":  "ON ERROR GOTO Here" + labels,
		"on event gosub": "ON TIMER(1) GOSUB Here" + labels,
	})
}

func TestOnErrorGotoZero(t *testing.T) {
	wantNoErrors(t, map[string]string{"zero": "ON ERROR GOTO 0\n"})
}
