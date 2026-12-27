package parser

import "testing"

// expectOneError fails the test unless want is the only parse error.
func expectOneError(t *testing.T, errs []string, want string) {
	t.Helper()
	if len(errs) != 1 || errs[0] != want {
		t.Errorf("got errors %q, want %q", errs, want)
	}
}

func TestOwnNamesAreNoErrors(t *testing.T) {
	for name, src := range map[string]string{
		"array":           "DIM INP(5)\nINP(1) = 2\nINP(2) = INP(1) + 1\n",
		"array_list":      "DIM A(3), INSTAT(5)\nINSTAT(1) = A(1)\n",
		"array_input":     "DIM INP(5)\nINPUT INP(1)\nREAD INP(2)\nSWAP INP(1), INP(2)\n",
		"array_suffix":    "DIM INP%(5)\nINP%(1) = 2\n",
		"redim":           "REDIM VARPTR(5)\nPRINT VARPTR(1)\n",
		"function":        "PRINT DIR$(\"x\")\nFUNCTION DIR$ (P$)\nDIR$ = P$\nEND FUNCTION\n",
		"function_no_arg": "PRINT INSTAT\nFUNCTION INSTAT\nINSTAT = 5\nEND FUNCTION\n",
		"parameter":       "SUB S (N, INP)\nPRINT INP\nEND SUB\n",
		"first_parameter": "SUB S (INP())\nPRINT INP(1)\nEND SUB\n",
		"screen":          "DIM SCREEN(5)\nSCREEN 9\nSCREEN(1) = 5\nPRINT SCREEN(1)\n",
		"variable":        "ENDMEM = 5\nPRINT ENDMEM\n",
		"plain_dir":       "DIR$ = \"C:\"\nPRINT DIR$\n",
		"screen_stmt":     "SCREEN 9\nSCREEN (9)\n",
	} {
		t.Run(name, func(t *testing.T) {
			_, errs := parse(src)
			expectNoErrors(t, errs)
		})
	}
}

// A use of the function in a declaration does not define the name.
func TestUseInDeclarationIsNoDefinition(t *testing.T) {
	for src, want := range map[string]string{
		"DIM A(INP(3))\n":         "1:7: INP is not supported",
		"CONST A = ENDMEM\n":      "1:11: ENDMEM is not supported",
		"DEF FNA(X) = INP(X)\n":   "1:14: INP is not supported",
		"IF ENDMEM = 5 THEN 10\n": "1:4: ENDMEM is not supported",
	} {
		_, errs := parse(src)
		expectOneError(t, errs, want)
	}
}

func TestIncludeComment(t *testing.T) {
	for src, want := range map[string]string{
		"PRINT 1\n'$INCLUDE: 'a.bi'\n":                   "2:1: $INCLUDE is not supported",
		"REM $include : 'a.bi'\n":                        "1:1: $INCLUDE is not supported",
		"PRINT 1 ' $INCLUDE: 'a.bi'\n":                   "1:9: $INCLUDE is not supported",
		"TYPE T\n'$INCLUDE: 'a.bi'\nA AS LONG\nEND TYPE": "2:1: $INCLUDE is not supported",
	} {
		_, errs := parse(src)
		expectOneError(t, errs, want)
	}
	_, errs := parse("' the $INCLUDE: 'x' of QBasic\n'$INCLUDE is a metacommand\n$IF 0\n'$INCLUDE: 'a.bi'\n$ENDIF\n'$DYNAMIC\n")
	expectNoErrors(t, errs)
}
