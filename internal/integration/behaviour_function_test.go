package integration

import "testing"

// Result, recursion and EXIT of FUNCTION.
func TestBehaviourFunction(t *testing.T) {
	const fib = `DECLARE FUNCTION FIB% (N%)
PRINT FIB%(10)
FUNCTION FIB% (N%)
IF N% < 2 THEN
FIB% = N%
ELSE
FIB% = FIB%(N%-1) + FIB%(N%-2)
END IF
END FUNCTION
`
	const exit = `DECLARE FUNCTION F% (X%)
PRINT F%(5)
FUNCTION F% (X%)
F% = 1
IF X% > 3 THEN
F% = 99
EXIT FUNCTION
END IF
END FUNCTION
`
	runBehaviour(t, []behaviourCase{
		{name: "func_recursive", want: "55", src: fib},
		{name: "func_exit", want: "99", src: exit},
		{name: "func_accumulate", want: "10", src: "PRINT S(4)\nFUNCTION S (N)\nS = 0\nFOR I = 1 TO N\nS = S + I\nNEXT\nS = S\nEND FUNCTION\n"},
		{name: "func_string", want: "x!", src: "PRINT G$(\"x\")\nFUNCTION G$ (A$)\nG$ = A$ + \"!\"\nEND FUNCTION\n"},
		{name: "exit_sub_still_works", want: "a b", src: "PRINT \"a\"\nCALL P\nPRINT \"b\"\nSUB P\nEXIT SUB\nPRINT \"no\"\nEND SUB\n"},
		{name: "func_name_without_suffix", want: "7", src: "PRINT F%(3)\nFUNCTION F% (N%)\nX! = 1\nF = N% * 2\nF = F + X!\nEND FUNCTION\n"},
		{name: "func_name_other_type", want: "2 ab 0", src: "PRINT F(1)\nFUNCTION F (N)\nF$ = \"ab\"\nF = N + 1\nPRINT F; \" \"; F$\nF = 0\nEND FUNCTION\n"},
		{name: "func_convert_args", want: "4 6", src: "X! = 3\nPRINT F%(X!); F%(X! + 2)\nFUNCTION F% (N%)\nF% = N% + 1\nEND FUNCTION\n"},
		{name: "func_by_reference", want: "4 4", src: "A% = 3\nB% = F%(A%)\nPRINT A%; B%\nFUNCTION F% (N%)\nN% = N% + 1\nF% = N%\nEND FUNCTION\n"},
		{name: "func_result_statements", want: "aXc 4 ? 9", src: "PRINT M$; C%; R%\nFUNCTION M$\nM$ = \"abc\"\nMID$(M$, 2, 1) = \"X\"\nEND FUNCTION\nFUNCTION C%\nFOR C% = 1 TO 3\nNEXT C%\nEND FUNCTION\nFUNCTION R%\nINPUT R%\nINCR R%\nEND FUNCTION\n", stdin: "8\n"},
		{name: "func_exit_in_gosub", want: "5", src: "PRINT F(1)\nFUNCTION F (N)\nF = 5\nGOSUB Check\nF = 6\nEXIT FUNCTION\nCheck:\nIF N = 1 THEN EXIT FUNCTION\nRETURN\nEND FUNCTION\n"},
	})
}
