package parser

import (
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

func TestParseOldOpen(t *testing.T) {
	for letter, mode := range map[string]string{
		"I": "INPUT", "O": "OUTPUT", "a": "APPEND", "R": "RANDOM", "B": "BINARY",
	} {
		prog, errs := parse(`OPEN "` + letter + `", #1, "f" : CLOSE`)
		expectNoErrors(t, errs)
		s := getStmt[*ast.OpenStatement](t, prog, 0)
		name, ok := s.Filename.(*ast.StringLiteral)
		if s.Mode != mode || !ok || name.Value != "f" || s.RecLen != nil {
			t.Errorf("%s: mode %q, file name %v, length %v", letter, s.Mode, s.Filename, s.RecLen)
		}
		getStmt[*ast.CloseStatement](t, prog, 1)
	}
	prog, errs := parse(`OPEN "R", 2, F$, 32`)
	expectNoErrors(t, errs)
	s := getStmt[*ast.OpenStatement](t, prog, 0)
	if n, ok := s.RecLen.(*ast.NumberLiteral); !ok || n.Value != 32 {
		t.Errorf("record length = %v, want 32", s.RecLen)
	}
}

func TestParseOldOpenErrors(t *testing.T) {
	for _, src := range []string{`OPEN "X", #1, "f"`, `OPEN M$, #1, "f"`, `OPEN "O", #1`} {
		if _, errs := parse(src); len(errs) != 1 {
			t.Errorf("%s: errors %v, want one", src, errs)
		}
	}
}
