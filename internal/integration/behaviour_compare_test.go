package integration

import "testing"

// Comparisons are numbers (-1 and 0), and any number can be a condition.
func TestBehaviourCompare(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "cmp_as_number", src: "A = 5\nB = 3\nX = A > B\nPRINT X\nPRINT (A > 3) AND 255\nIF NOT (A = 3) THEN PRINT \"ok\"\nIF INSTR(\"a<b\", \"<\") THEN PRINT \"found\"\n", want: "-1 255 ok found"},
		{name: "cmp_print", src: "PRINT 1 = 1; 1 = 2\n", want: "-1 0"},
		{name: "not_without_parens", src: "A = 5\nIF NOT A = 3 THEN PRINT \"ok\"\n", want: "ok"},
		{name: "not_equal_values", src: "A = 3\nIF NOT A = 3 THEN PRINT \"bad\" ELSE PRINT \"ok\"\n", want: "ok"},
		{name: "not_and", src: "A = 0\nB = 0\nPRINT NOT A AND B\nPRINT -2 ^ 2\n", want: "0 -4"},
		{name: "and_or", src: "IF 1 < 2 AND 3 < 4 THEN PRINT \"a\"\nIF 1 > 2 OR 3 < 4 THEN PRINT \"b\"\n", want: "a b"},
		{name: "logic_ops", src: "A = 1\nB = 2\nPRINT (A < B) XOR (A > B)\nPRINT (A < B) EQV (A > B)\nPRINT (A < B) IMP (A > B)\n", want: "-1 0 0"},
		{name: "string_cmp", src: "IF \"a\" < \"b\" THEN PRINT \"lt\"\nX% = \"a\" = \"b\"\nPRINT X%\n", want: "lt 0"},
		{name: "do_until_eof", src: "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT #1, 7\nCLOSE #1\nOPEN \"t.txt\" FOR INPUT AS #1\nDO UNTIL EOF(1)\nINPUT #1, X\nPRINT X\nLOOP\n", want: "7"},
		{name: "while_not_eof", src: "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT #1, 7\nCLOSE #1\nOPEN \"t.txt\" FOR INPUT AS #1\nWHILE NOT EOF(1)\nINPUT #1, X\nPRINT X\nWEND\n", want: "7"},
		{name: "cmp_in_arithmetic", src: "A% = 5\nB! = 1.5\nC& = 70000\nPRINT B! * (A% > 3); C& + (A% = 5); -(A% > 3)\nDIM Z(3)\nZ(2) = A% > 3\nPRINT Z(1 - (A% > 3))\n", want: "-1.5 69999 1 -1"},
		{name: "cmp_as_argument", src: "PRINT Twice(3 > 2); ABS(3 > 2)\nFUNCTION Twice(N)\nTwice = N * 2\nEND FUNCTION\n", want: "-2 1"},
		{name: "select_true", src: "A = 5\nSELECT CASE -1\nCASE A < 3\nPRINT \"low\"\nCASE A > 3\nPRINT \"high\"\nEND SELECT\n", want: "high"},
	})
}
