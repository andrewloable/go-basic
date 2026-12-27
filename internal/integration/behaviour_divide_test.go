package integration

import "testing"

// The / operator is always a floating-point division.
func TestBehaviourDivide(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "div_int_vars", src: "A% = 7\nB% = 2\nPRINT A% / B%\nPRINT 7 / 2\nPRINT B% ^ 3\n", want: "3.5 3.5 8"},
		{name: "div_defint", src: "DEFINT A-Z\nA = 7\nB = 2\nPRINT A / B\n", want: "3.5"},
		{name: "div_assign", src: "X = 1 / 4\nPRINT X\n", want: ".25"},
		{name: "div_single", vmSkip: vmNoSingle, src: "A = 1\nB = 3\nPRINT A / B\n", want: ".3333333"},
		{name: "div_mixed", src: "A% = 1\nB! = 4\nC& = 10\nD# = 8\nPRINT A% / B!; C& / B!; D# / A%; B! / 8\n", want: ".25 2.5 8 .5"},
		{name: "div_literal_to_int", src: "A% = 9 / 3\nDIM B(10)\nB(6 / 2) = 1\nFOR I% = 1 TO 5 / 2\nPRINT I%\nNEXT\nPRINT A%; B(3)\n", want: "1 2 3 1"},
		{name: "div_in_expression", src: "A% = 7\nX! = 1\nPRINT X! + A% / 2; A% / 2 * 2; 2 ^ 3 + A%\nIF A% / 2 > 3 THEN PRINT \"gt\"\n", want: "4.5 7 15 gt"},
		{name: "div_literal_not_whole", src: "A% = 7 / 2\nPRINT \"ok\"\n", want: "ok"},
		{name: "div_select", src: "A% = 6\nB% = 3\nC! = 3.5\nSELECT CASE A% / 2\nCASE C!\nPRINT \"no\"\nCASE B% TO C!\nPRINT \"yes\"\nEND SELECT\n", want: "yes"},
		{name: "idiv_unchanged", src: "PRINT 7 \\ 2\n", want: "3"},
	})
}
