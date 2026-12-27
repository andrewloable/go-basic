package semantic

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
)

func resolveSource(t *testing.T, src string) []string {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("parse errors: %v", errs)
	}
	_, errs := NewResolver(prog).Resolve()
	return errs
}

func TestNestedLabelsAreDefined(t *testing.T) {
	const jump = "GOTO Here\nHere:\nPRINT 1\n"
	cases := map[string]string{
		"if":          "IF A = 1 THEN\n" + jump + "END IF\n",
		"elseif":      "IF A = 1 THEN\nPRINT 2\nELSEIF A = 2 THEN\n" + jump + "END IF\n",
		"else":        "IF A = 1 THEN\nPRINT 2\nELSE\n" + jump + "END IF\n",
		"for":         "FOR I = 1 TO 2\n" + jump + "NEXT I\n",
		"while":       "WHILE A < 1\n" + jump + "A = A + 1\nWEND\n",
		"do":          "DO\n" + jump + "LOOP UNTIL A = 0\n",
		"case":        "SELECT CASE A\nCASE 1\n" + jump + "END SELECT\n",
		"case else":   "SELECT CASE A\nCASE 1\nPRINT 2\nCASE ELSE\n" + jump + "END SELECT\n",
		"sub":         "SUB S\n" + jump + "END SUB\n",
		"function":    "FUNCTION F(X)\n" + jump + "F = X\nEND FUNCTION\n",
		"def fn":      "DEF FNA(X)\n" + jump + "FNA = X\nEND DEF\n",
		"line number": "10 FOR J = 1 TO 3\n20 IF J = 2 THEN GOTO 40\n40 NEXT J\n",
	}
	for name, src := range cases {
		t.Run(name, func(t *testing.T) {
			if errs := resolveSource(t, src); len(errs) > 0 {
				t.Errorf("unexpected errors: %v", errs)
			}
		})
	}
}

// A variable or SUB is not a jump target, even when its name matches.
func TestGotoNonLabelIsUndefined(t *testing.T) {
	errs := resolveSource(t, "Count = 1\nGOTO Count\n")
	if len(errs) != 1 || !strings.Contains(errs[0], "undefined label") {
		t.Errorf("got %v, want one undefined label error", errs)
	}
}

func TestDimAfterLabelOrErase(t *testing.T) {
	for _, src := range []string{
		"Score:\nDIM Score\nGOTO Score\n",
		"DIM A(10)\nERASE A\nDIM A(5)\n",
		"DIM A$(10)\nERASE A$\nDIM A$(5)\n",
	} {
		if errs := resolveSource(t, src); len(errs) > 0 {
			t.Errorf("%q: unexpected errors: %v", src, errs)
		}
	}
	for _, src := range []string{
		"DIM A(10)\nDIM A(5)\n",
		"DIM A(10)\nERASE A\nDIM A(5)\nDIM A(6)\n",
	} {
		if errs := resolveSource(t, src); len(errs) != 1 {
			t.Errorf("%q: got %v, want one duplicate DIM error", src, errs)
		}
	}
}
