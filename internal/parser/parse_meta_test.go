package parser

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

func TestMetaErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"if_open", "$IF 1\nPRINT 1\n", "1:1: $IF without $ENDIF"},
		{"if_open_skipped", "PRINT 1\n$IF 0\nPRINT 1\n", "2:1: $IF without $ENDIF"},
		{"endif_alone", "PRINT 1\n$ENDIF\n", "$ENDIF without $IF"},
		{"else_alone", "$ELSE\n", "$ELSE without $IF"},
		{"else_twice", "$IF 1\n$ELSE\n$ELSE\n$ENDIF\n", "$ELSE after $ELSE"},
		{"else_twice_false", "$IF 0\n$ELSE\n$ELSE\n$ENDIF\n", "$ELSE after $ELSE"},
		{"not_constant", "$IF A = 1\n$ENDIF\n", "not a constant"},
		{"no_condition", "$IF\n$ENDIF\n", "$IF without condition"},
		{"undefined", "PRINT %X\n", "undefined named constant %X"},
		{"bad_value", "%X = A\n", "value of %X is not a constant"},
		{"include", "$INCLUDE \"a.bas\"\n", "$INCLUDE is not supported"},
		{"after_colon", "A = 1: $IF 0\n", "$IF must be the first statement of the line"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, errs := parse(tc.src)
			if len(errs) != 1 || !strings.Contains(errs[0], tc.want) {
				t.Errorf("got %q, want one error with %q", errs, tc.want)
			}
		})
	}
}

func TestMetaAddsNoStatement(t *testing.T) {
	prog, errs := parse("$DYNAMIC\n%A = 1\n$IF %A\n$ENDIF\n$STACK 1000\n$IF 0\nPRINT \"\n$INCLUDE \"x\"\n$ENDIF\n")
	expectNoErrors(t, errs)
	if len(prog.Statements) != 0 {
		t.Errorf("got %d statements, want 0", len(prog.Statements))
	}
}

func TestMetaInsideTypeAndSelect(t *testing.T) {
	prog, errs := parse("TYPE T\n$IF 0\nA AS INTEGER\n$ELSE\nB AS INTEGER\n$ENDIF\nEND TYPE\n" +
		"SELECT CASE X\n$IF 0\nCASE 1\nPRINT 1\n$ENDIF\nCASE 2\nPRINT 2\nEND SELECT\n")
	expectNoErrors(t, errs)
	if f := getStmt[*ast.TypeBlockStatement](t, prog, 0).Fields; len(f) != 1 || f[0].Name != "B" {
		t.Errorf("fields: %v", f)
	}
	for _, s := range prog.Statements {
		if sel, ok := s.(*ast.SelectCaseStatement); ok {
			if len(sel.Cases) != 1 {
				t.Errorf("got %d cases, want 1", len(sel.Cases))
			}
			return
		}
	}
	t.Error("no SELECT CASE")
}

func TestEvalConst(t *testing.T) {
	cases := map[string]int64{
		"1 + 2 * 3": 7, "(1 + 2) * 3": 9, "-4 - 1": -5, "NOT 0": -1, "&HFF": 255,
		"2 = 2": -1, "2 <> 2": 0, "1 < 2": -1, "1 > 2": 0, "2 <= 2": -1, "1 >= 2": 0,
		"6 AND 3": 2, "6 or 3": 7,
	}
	for src, want := range cases {
		if got, ok := evalConst(newParserFromInput(src).parseExpression(PREC_LOWEST)); !ok || got != want {
			t.Errorf("%s: got %d %v, want %d", src, got, ok, want)
		}
	}
	for _, src := range []string{"A", "1.5", "\"x\"", "1 + A"} {
		if _, ok := evalConst(newParserFromInput(src).parseExpression(PREC_LOWEST)); ok {
			t.Errorf("%s: want not constant", src)
		}
	}
}
