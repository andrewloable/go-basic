package semantic

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
)

// Wrong programs that the second review round found: without these checks they gave
// an error of the Go compiler, or a wrong value.
func TestCheckRound2(t *testing.T) {
	for src, want := range map[string]string{
		"PRINT CEIL; LOG2":           "",
		"PRINT LEN&(\"ab\")":         "1:7: LEN is a function without a type suffix",
		"PRINT FRE#(0)":              "1:7: FRE is a function without a type suffix",
		"DIM A(3): PRINT UBOUND&(A)": "1:17: UBOUND is a function without a type suffix",
		"DIM POS%(5): PRINT POS%(0)": "",
		"SUB S (Q() AS LONG, Q AS LONG)\nDIM Q AS STRING\nEND SUB": "2:5: duplicate DIM",
		"PRINT STICK%(0)": "1:7: STICK is a function without a type suffix",
		"CONST M$ = 5":    "1:12: type mismatch",
		"FOR I = 1 TO 2\nP: PRINT\nNEXT\nSUB P\nEND SUB":      "2:1: duplicate definition: P followed by a colon is a label",
		"SUB Q\nP: PRINT\nEND SUB\nSUB P\nEND SUB":            "2:1: duplicate definition: P followed by a colon is a label",
		"SUB Q\nP: PRINT\nEND SUB\nFUNCTION P$\nEND FUNCTION": "",
		"CONST M$ = RND":            "1:12: type mismatch",
		"CONST A$ = \"x\", M$ = A$": "",
		"SUB S (A() AS LONG)\nDIM A AS LONG\nDIM A AS LONG\nEND SUB":     "3:5: duplicate DIM",
		"CALL S(VAL)\nPRINT VAL\nSUB S(X)\nX = 5\nEND SUB":               "",
		"DIM SHARED A(3) AS INTEGER\nSUB S\nDIM A(3) AS STRING\nEND SUB": "3:5: duplicate definition: A is a shared array of INTEGER",
		"DIM A(-5)":                        "1:7: the upper bound",
		"DIM B(5 TO 1)":                    "1:7: the upper bound",
		"DIM B(-3 TO -1)":                  "",
		"DIM A%(-.4)":                      "",
		"PRINT LEFT$(\"a\")":               "1:7: wrong number of arguments for LEFT$: expected 2, got 1",
		"PRINT MID$(\"a\")":                "1:7: wrong number of arguments for MID$: expected 2 or 3, got 1",
		"PRINT SIN()":                      "1:7: wrong number",
		"PRINT INT":                        "1:7: wrong number",
		"PRINT CHR$ 65":                    "1:7: wrong number",
		"VAL = 5\nPRINT VAL":               "",
		"PRINT RND; RND(1)":                "",
		"PRINT POS(0); FRE(0)":             "",
		"PRINT TAB(5); SPC(2)":             "",
		"X = TAB(5)":                       "1:5: TAB can only be an item of PRINT",
		"PRINT SPC(5) + 1":                 "1:7: SPC can only be an item of PRINT",
		"INPUT \"a\"":                      "1:1: a variable is expected",
		"READ":                             "1:1: a variable is expected",
		"INPUT ERR":                        "1:7: a variable is expected, but ERR is a function",
		"GET (1,2)-(3,4)":                  "1:1: a numeric array",
		"PUT (1,2), Q":                     "1:12: type mismatch: Q is no array",
		"DIM A$(5)\nPUT (1,2), A$":         "2:12: type mismatch: a numeric array",
		"REDIM W(3)\nREDIM W(5) AS STRING": "2:7: duplicate definition: W is an array of SINGLE",
		"REDIM W(3) AS INTEGER\nREDIM W(5) AS LONG":         "2:7: duplicate definition: W is an array of INTEGER",
		"REDIM W(3) AS INTEGER\nREDIM W(5)":                 "",
		"SUB S\nSHARED S\nEND SUB":                          "2:8: duplicate definition: S is a SUB",
		"FUNCTION F AS FOO\nEND FUNCTION":                   "1:1: undefined TYPE FOO",
		"S(3) = 5\nR S\nSUB R (Z())\nPRINT Z(3)\nEND SUB":   "2:3: type mismatch: S is no array",
		"S(3) = 5\nR S()\nSUB R (Z())\nPRINT Z(3)\nEND SUB": "",
		"TYPE T\nA AS INTEGER\nB AS NONE\nEND TYPE":         "3:1: undefined TYPE NONE",
		// Round 6.
		"WRITE 1;":             "1:9: expected a value after ;",
		"PRINT 32768%":         "1:7: the number 32768% is too large",
		"C& = 5 - 2147483648&": "1:10: the number 2147483648& is too large",
		// Round 5.
		"caf\xe9 = 1":           "1:4: only letters from A to Z",
		"\xe9t = 1":             "1:1: only letters from A to Z",
		"PRINT \"\xe9\" ' \xe9": "",
		"_ = 1":                 "1:1: ",
		"SUB S (V())\nPRINT UBOUND(V, 2147483647)\nEND SUB": "2:7: UBOUND: an array has 1 to 60 dimensions",
		"PRINT SGN%(2)":                   "1:7: SGN is a function without a type suffix",
		"DIM SGN%(2)":                     "",
		"REDIM Q AS STRING * 3":           "1:7: REDIM needs the bounds",
		"PRINT 40000%":                    "1:7: the number 40000% is too large",
		"PRINT 65.6&":                     "1:7: the number 65.6& is too large",
		"PRINT 3000000000&":               "1:7: the number 3000000000& is too large",
		"A% = -32768%: B& = -2147483648&": "",
		"DATA 40000%, 1.5&\nREAD A$, B$":  "",
		"REG(1) = 5\nPRINT REG(1)":        "",
		"P\nPRINT LOG2(8)\nSUB P\nLOG2 = 3\nPRINT LOG2\nEND SUB": "",
		"COMMON SHARED A()\nOPTION BASE 1\nDIM A(3)":             "",
		"BEEP \"a\"":                         "1:6: type mismatch",
		"LOCATE 1, 1, \"a\"":                 "1:14: type mismatch",
		"A = 1\nIF A = 1, GOTO 10\n10 PRINT": "",
		// Round 4.
		"READ INCR\nPRINT INCR\nDATA 1":                              "",
		"DEFINT A-Z\nINCR% = 4\nPRINT INCR":                          "",
		"INPUT A, DECR\nPRINT DECR":                                  "",
		"GOTO INCR\nINCR:\nPRINT 1":                                  "",
		"INCR A: DECR A\nIF A THEN INCR A ELSE DECR A\n10 INCR A, 2": "",
		"MTIMER = 5\nPRINT MTIMER":                                   "",
		"PRINT LPOS(1)":                                              "1:7: LPOS is not supported",
		"A$ = MKMD$(1.5)":                                            "1:6: MKMD$ is not supported",
		"PRINT SADD(\"abc\")":                                        "1:7: SADD is not supported",
		"REG = 5\nPRINT REG":                                         "",
		"DIM SADD(3)\nPRINT SADD(1)":                                 "",
		"DIM A(2)\nOPTION BASE 1":                                    "2:1: OPTION BASE must come before",
		"DIM A\nOPTION BASE 1\nDIM B(2)":                             "",
		// Round 3.
		"PRINT \"x\" = FRE(\"\")":          "1:11: type mismatch",
		"A$ = POS(0)":                      "1:1: type mismatch",
		"GET$ 1, 6":                        "1:1: a variable is expected",
		"CONST M = N * 2\nCONST N = 10":    "1:11: the value is not a constant expression: N is no constant",
		"CONST N = 10, M = N * 2\nPRINT M": "",
		"CONST A = 1\nSUB S\nCONST A = A + 1\nPRINT A\nEND SUB": "",
		"CONST $ = 5":                      "1:7: expected the name of a constant",
		"CONST A 5":                        "1:9: expected =",
		"CALL S(S())\nSUB S(A())\nEND SUB": "1:8: type mismatch",
		"DIM A(3)\nCALL S(A())\nSUB S(M())\nPRINT UBOUND(M, 2)\nEND SUB":    "4:7: UBOUND: array M has no dimension 2",
		"DIM A(3, 3)\nCALL S(A())\nSUB S(M())\nPRINT UBOUND(M, 2)\nEND SUB": "",
		"DEF FNA(X) = FNA + X":                         "1:14: wrong number of arguments",
		"DEF X(Y) = Y":                                 "1:5: expected FN after DEF",
		"DEF SEG = 5":                                  "",
		"FUNCTION F(F)\nF = 1\nEND FUNCTION":           "1:12: duplicate definition: F is a FUNCTION",
		"FUNCTION N%\nSHARED N%\nN% = 1\nEND FUNCTION": "2:8: duplicate definition: N% is a FUNCTION",
		"SHARED S":                                     "1:1: SHARED is allowed only in a SUB",
		"COMMON SHARED S\nDIM SHARED T":                "",
		"TYPE T\nN AS INTEGER * 10\nEND TYPE":          "2:14: ",
		"VAL = VAL(\"5\")":                             "1:1: VAL is a function and cannot be a variable",
		"X = RND(1)\nS RND\nSUB S(A)\nEND SUB":         "",
		"CEIL = 3\nPRINT CEIL":                         "",
		"LINE INPUT \"a\" X$":                          "1:16: expected ;",
		"LINE INPUT #1 X$":                             "1:15: expected a comma",
		"FUNCTION F%(X) AS LONG\nEND FUNCTION":         "1:10: F% is INTEGER",
		"TYPE T\nA% AS INTEGER\nEND TYPE":              "2:1: the name of a field cannot have a type suffix",
		"CEIL = CEIL(2.5)":                             "1:1: CEIL is a function and cannot be a variable",
		"CALL 'S\nSUB S\nEND SUB":                      "1:6: expected the name of the SUB",
		"LINE":                                         "1:5: expected -",
		"LINE (1,1) (9,9)":                             "1:12: expected -",
		"LINE -(9,9)":                                  "",
		"LINE STEP(1,1)-STEP(9,9), , B":                "",
		"DIM A(9)\nGET (0,0) (5,5), A":                 "2:11: expected -",
		"DIM A(9)\nGET (0,0), A":                       "2:10: expected -",
		"PRINT #1 \"a\"":                               "1:10: expected a comma",
		"PRINT #1":                                     "",
		"PRINT USING \"##\" 5":                         "1:18: expected ;",
		"INPUT \"a\" x":                                "1:11: expected ; or a comma",
		"DIM A% AS LONG":                               "1:5: A% is INTEGER because of its suffix, not LONG",
		"SUB S(A$ AS INTEGER)\nEND SUB":                "1:7: A$ is STRING",
		"DIM A% AS INTEGER, B$ AS STRING * 5":          "",
		"SUB A(5)\nEND SUB":                            "1:7: expected the name of a parameter",
		"PRINT INPUT$(()":                              "1:",
	} {
		p := parser.New(lexer.New(src + "\n"))
		program := p.ParseProgram()
		_, errs := NewResolver(program).Resolve()
		got := strings.Join(append(p.Errors(), errs...), "\n")
		if first, _, more := strings.Cut(got, "\n"); more && strings.HasPrefix(src, "LINE (") {
			t.Errorf("%q: more errors than %q: %q", src, first, got)
		}
		if want == "" && got != "" || !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q, want %q", src, got, want)
		}
	}
}
