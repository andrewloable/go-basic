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
	} {
		p := parser.New(lexer.New(src + "\n"))
		program := p.ParseProgram()
		_, errs := NewResolver(program).Resolve()
		got := strings.Join(append(p.Errors(), errs...), "\n")
		if want == "" && got != "" || !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q, want %q", src, got, want)
		}
	}
}
