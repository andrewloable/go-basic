package parser

import (
	"strings"
	"testing"
)

func TestUnclosedBlocks(t *testing.T) {
	for name, c := range map[string]struct{ src, want string }{
		"if":       {"A = 1\nIF A THEN\nPRINT 1\n", "2:1: IF without END IF"},
		"else":     {"A = 1\nIF A THEN\nPRINT 1\nELSE\nPRINT 2\n", "2:1: IF without END IF"},
		"select":   {"A = 1\nSELECT CASE A\nCASE 1\nPRINT 1\n", "2:1: SELECT without END SELECT"},
		"while":    {"A = 1\nWHILE A\nPRINT 1\n", "2:1: WHILE without WEND"},
		"do":       {"A = 1\nDO\nPRINT 1\n", "2:1: DO without LOOP"},
		"for":      {"A = 1\nFOR I = 1 TO 2\nPRINT 1\n", "2:1: FOR without NEXT"},
		"sub":      {"A = 1\nSUB S\nPRINT 1\n", "2:1: SUB without END SUB"},
		"function": {"A = 1\nFUNCTION F(X)\nF = 1\n", "2:1: FUNCTION without END FUNCTION"},
		"def fn":   {"A = 1\nDEF FNA(X)\nFNA = 1\n", "2:1: DEF FN without END DEF"},
		"type":     {"A = 1\nTYPE P\nX AS INTEGER\n", "2:1: TYPE without END TYPE"},
		"in sub":   {"SUB S\nIF 1 THEN\nPRINT 1\nEND SUB\nPRINT 2\n", "2:1: IF without END IF"},
		"in loop":  {"FOR I = 1 TO 2\nWHILE 1\nNEXT\n", "2:1: WHILE without WEND"},
		"in if":    {"IF 1 THEN\nFOR I = 1 TO 2\nEND IF\n", "2:1: FOR without NEXT"},
		"no if":    {"PRINT 1\nEND IF\n", "2:1: END IF without IF"},
		"stray":    {"SUB S\nEND IF\nPRINT 1\nEND SUB\n", "2:1: END IF without IF"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, errs := parse(c.src); len(errs) != 1 || errs[0] != c.want {
				t.Errorf("got %q, want %q", errs, c.want)
			}
		})
	}
}

func TestExtraTextAfterStatement(t *testing.T) {
	for _, src := range []string{
		"A = 1 B = 2\n", "GOTO 10 20\n", "GOSUB 10 20\n", "CLS PRINT 1\n",
		"IF A THEN 10 20\n", "IF A THEN B = 1 C = 2\n",
		"FOR I = 1 TO 2 PRINT I\nNEXT\n", "FOR I = 1 TO 2\nNEXT I PRINT I\n",
		"WHILE A PRINT 1\nWEND\n", "DO PRINT 1\nLOOP\n",
		"SELECT CASE A B\nCASE 1\nEND SELECT\n", "SELECT CASE A\nCASE 1 PRINT 1\nEND SELECT\n",
		"SUB S PRINT 1\nEND SUB\n", "TYPE P\nX AS INTEGER Y AS INTEGER\nEND TYPE\n",
		"DATA \"a\" b\n",
	} {
		_, errs := parse(src)
		if len(errs) != 1 || !strings.Contains(errs[0], "expected end of statement") {
			t.Errorf("%q: got %q, want one \"expected end of statement\"", src, errs)
		}
	}
}

func TestStatementErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"RETURN 100\n", "1:1: RETURN with a label is not supported"},
		{"RETURN Again\n", "1:1: RETURN with a label is not supported"},
		{"SELECT CASE A\nPRINT 1\nCASE 1\nEND SELECT\n", "2:1: expected CASE after SELECT CASE"},
		{"GOTO\nPRINT 1\n", "1:5: expected a label or line number, got EOL"},
	} {
		if _, errs := parse(c.src); len(errs) != 1 || errs[0] != c.want {
			t.Errorf("%q: got %q, want %q", c.src, errs, c.want)
		}
	}
}

func TestStatementEndAccepted(t *testing.T) {
	for _, src := range []string{
		"10 A = 1: B = 2 ' note\n", "Again: PRINT 1\n", "SUB S STATIC\nEND SUB\n", "DEF FNA(X) STATIC\nFNA = X\nEND DEF\n",
		"TYPE P\n10 N AS STRING * 20 ' name\n20 END TYPE\n", "%DATA = 1\nPRINT %DATA + 1\n",
	} {
		_, errs := parse(src)
		expectNoErrors(t, errs)
	}
}
