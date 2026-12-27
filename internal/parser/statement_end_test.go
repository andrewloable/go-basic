package parser

import (
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

func TestElseEndsStatementWithoutArguments(t *testing.T) {
	for _, stmt := range []string{
		"CLOSE", "WRITE", "RANDOMIZE", "COLOR", "LOCATE", "SCREEN", "PALETTE",
		"CLEAR", "WINDOW", "VIEW", "VIEW PRINT", "CLS", "BEEP", "RESTORE",
		"RESUME", "RETURN", "END", "STOP", "SYSTEM", "FOO", "FOO 1", "FOO (1)",
		"CLEAR , , 2000", "PRINT", "CLOSE #1", "ON A GOTO 10, 20",
	} {
		t.Run(stmt, func(t *testing.T) {
			prog, errs := parse("IF A THEN " + stmt + " ELSE B = 1\n")
			expectNoErrors(t, errs)
			s := getStmt[*ast.IfStatement](t, prog, 0)
			if len(prog.Statements) != 1 || len(s.ThenBlock) != 1 || len(s.ElseBlock) != 1 {
				t.Errorf("got %d statements, %d THEN, %d ELSE; want 1 of each",
					len(prog.Statements), len(s.ThenBlock), len(s.ElseBlock))
			}
		})
	}
}

func TestTypeBlockComments(t *testing.T) {
	prog, errs := parse("TYPE P ' point\n' coordinates\nX AS INTEGER ' across\nY AS INTEGER\nEND TYPE\n")
	expectNoErrors(t, errs)
	if s := getStmt[*ast.TypeBlockStatement](t, prog, 0); len(s.Fields) != 2 {
		t.Errorf("got fields %v, want X and Y", s.Fields)
	}
}

func TestCommonShared(t *testing.T) {
	prog, errs := parse("COMMON SHARED A(), B\nSHARED C(), D$\n")
	expectNoErrors(t, errs)
	s := getStmt[*ast.ScopeStatement](t, prog, 0)
	if s.Modifier != "COMMON" || !s.IsShared || len(s.Variables) != 2 || s.Variables[0] != "A" || s.Variables[1] != "B" {
		t.Errorf("COMMON SHARED: got %+v", s)
	}
	s = getStmt[*ast.ScopeStatement](t, prog, 1)
	if s.Modifier != "SHARED" || s.IsShared || len(s.Variables) != 2 {
		t.Errorf("SHARED: got %+v", s)
	}
}

func TestImplicitCallErrors(t *testing.T) {
	for _, src := range []string{"S 2 3\n", "A(1, 2)\n", "S * 2\n", "S , 2\n"} {
		if _, errs := parse(src); len(errs) == 0 {
			t.Errorf("%q: want a parse error", src)
		}
	}
}
