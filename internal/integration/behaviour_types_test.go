package integration

import (
	"strings"
	"testing"
)

// Names with the default suffix, and the types of literals, constants and
// expressions.
func TestBehaviourTypes(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		// A name without a suffix is the name with its default suffix.
		{name: "suffix_default", want: "5 6", src: "A! = 5: PRINT A\nB = 6: PRINT B!\n"},
		{name: "suffix_defint", want: "5 7 1.5", src: "DEFINT A-Z\nA% = 5: PRINT A\nB = 7: PRINT B%\nC! = 1.5: C = 9: PRINT C!\n"},
		{name: "suffix_defint_range", want: "5 0 2.5", src: "DEFINT A-C, X\nX% = 5: PRINT X\nD% = 3: PRINT D\nD! = 2.5: PRINT D\n"},
		{name: "suffix_deftype_after_use", want: "3 3", src: "A% = 2.7\nPRINT A; A%\nDEFINT A\n"},
		{name: "suffix_defstr", want: "ab cd 3 e", src: "DEFSTR S\nS$ = \"ab\": PRINT S; \" \";\nS = \"cd\": PRINT S$;\nDATA e\nPRINT LEN(S + \"x\");\nREAD S$: PRINT S\nT$ = CHR$(65)\n"},
		{name: "suffix_array", want: "4 5 1", src: "DIM A(3), B!(3)\nA!(1) = 4: B(2) = 5: A! = 1\nPRINT A(1); B!(2); A\n"},
		{name: "suffix_param", want: "4 5", src: "CALL S(4)\nCALL T(5)\nSUB S(X!)\nPRINT X\nEND SUB\nSUB T(X)\nPRINT X!\nEND SUB\n"},
		{name: "suffix_param_array", want: "7", src: "DIM A(2)\nA!(1) = 7\nCALL S(A!())\nSUB S(B!())\nPRINT B(1)\nEND SUB\n"},
		{name: "suffix_shared", want: "3 4", src: "A! = 3\nCALL S\nPRINT A\nSUB S\nSHARED A\nPRINT A!\nA! = 4\nEND SUB\n"},
		{name: "suffix_dim_shared", want: "3 4", src: "DIM SHARED A!\nA = 3\nCALL S\nPRINT A\nSUB S\nPRINT A\nA! = 4\nEND SUB\n"},
		{name: "suffix_static", want: "1 2", src: "CALL S: CALL S\nSUB S\nSTATIC N!\nN = N + 1\nPRINT N!\nEND SUB\n"},
		{name: "suffix_local", want: "2 1", src: "A = 1\nCALL S\nPRINT A!\nSUB S\nLOCAL A!\nA = 2\nPRINT A!\nEND SUB\n"},
		{name: "suffix_function", want: "6 7", src: "PRINT F(5); G!(5)\nFUNCTION F!(X)\nF = X! + 1\nEND FUNCTION\nFUNCTION G(X!)\nG! = X + 2\nEND FUNCTION\n"},
		{name: "suffix_def_fn", want: "6 7 8", src: "K! = 1\nDEF FNA!(X) = X! + K\nDEF FNB(X!)\nFNB! = X + 2\nEND DEF\nPRINT FNA(5); FNB!(5); FN A(7)\n"},
		{name: "suffix_const", want: "3 1.5 1.5 3", src: "CONST N = 3, H! = 1.5\nPRINT N!; H; H!\nCALL S\nSUB S\nPRINT N!\nEND SUB\n"},
		{name: "suffix_for", want: "1 2 3", src: "FOR I! = 1 TO 2\nPRINT I\nNEXT I\nPRINT I!\n"},
		{name: "suffix_input", want: "? 8", stdin: "8\n", src: "INPUT A!\nPRINT A\n"},
		// A name with another type stays another variable.
		{name: "suffix_dim_as", want: "7 1.5 7", src: "DIM X AS INTEGER\nX = 2.7: X! = 1.5: X% = 7\nPRINT X; X!; X%\n"},
		{name: "suffix_dim_as_default", want: "1.5", src: "DIM X AS SINGLE\nX! = 1.5\nPRINT X\n"},
		{name: "suffix_dim_as_scope", want: "3 1.5 5", src: "X! = 5\nCALL S(2.7)\nPRINT X\nSUB S(BYVAL X AS INTEGER)\nX! = 1.5\nPRINT X; X!\nEND SUB\n"},
		{name: "suffix_dim_as_array", vmSkip: "an array and a scalar of one name have the same type in the VM", want: "x 5", src: "DIM A(3) AS STRING\nA(1) = \"x\": A! = 5\nPRINT A(1); A\n"},
		{name: "suffix_keyword", want: "4 5", src: "NAME! = 4: LEN! = 5\nPRINT NAME!; LEN!\n"},
		{name: "suffix_record", want: "3 4", src: "TYPE T\nN AS INTEGER\nEND TYPE\nDIM P AS T\nP.N = 2.7: Q! = 4\nPRINT P.N; Q\n"},

		// Large literals and mixed expressions.
		{name: "large_literal", want: "1 40005 2 3 1", src: "A% = 5: IF A% < 40000 THEN PRINT 1\nPRINT A% + 40000\nSELECT CASE A%\nCASE IS < 40000: PRINT 2\nEND SELECT\nSELECT CASE A%\nCASE 40000 TO 50000: PRINT 0\nCASE ELSE: PRINT 3\nEND SELECT\nIF A% < 3000000000 THEN PRINT 1\n"},
		{name: "expr_sgn", want: "-6 2.5", src: "X! = -2: A% = 6\nPRINT SGN(X!) * A%; SGN(A%) + 1.5\n"},
		{name: "expr_function", want: "6.5 7.5 3 4", src: "X! = 1.5\nPRINT Fiv + X!; Six(1) + X!; Fiv / 2 + .5; G%(3)\nFUNCTION Fiv%\nFiv% = 5\nEND FUNCTION\nFUNCTION Six%(N)\nSix = N + 5\nEND FUNCTION\nFUNCTION G(N) AS INTEGER\nG = N + 1\nEND FUNCTION\n"},
		{name: "expr_def_fn", want: "4.5", src: "DEF FNA%(X) = X + 1\nY! = 1.5\nPRINT FNA(2) + Y!\n"},
		{name: "expr_field", want: "4.5", src: "TYPE T\nX AS INTEGER\nEND TYPE\nDIM P(2) AS T\nP(1).X = 3: Z! = 1.5\nPRINT P(1).X + Z!\n"},
		{name: "expr_incr", want: "3.5 4 1.5", src: "X! = 1.5: Y% = 2: INCR X!, Y%\nPRINT X!\nX! = 3.5: INCR Z%, X!: PRINT Z%\nX! = 3.5: DECR X!, Y%: PRINT X!\n"},
		{name: "power_left", want: "64 .5 -4", src: "PRINT 2 ^ 3 ^ 2; 2 ^ -1; -2 ^ 2\n"},
		{name: "no_wrap", want: "40000 40000", src: "A% = 200: PRINT A% * 200\nB% = 20000: C% = 20000: X = B% + C%: PRINT X\n"},
		{name: "const_list", want: "10 2 ab", src: "CONST N = 10, T = 2, S$ = \"ab\"\nPRINT N; T; S$\n"},
		{name: "input_array", vmSkip: "an array and a scalar of one name have the same type in the VM", want: "? hello 1", stdin: "hello\n", src: "A = 1: DIM A(3) AS STRING: INPUT A(1)\nPRINT A(1); A\n"},
		{name: "err_type", want: "yes 2.5", vmSkip: "the VM has no ON ERROR", src: "ON ERROR GOTO H\nN% = 5\nERROR 5\nPRINT Z\nEND\nH:\nIF ERR = N% THEN PRINT \"yes\"\nY! = -2.5\nZ = ERR + Y!\nRESUME NEXT\n"},

		// Types of literals and constants.
		{name: "literal_double", want: "123456.789 12345678.9 1.5 .1234567 .12345678", src: "PRINT 123456.789; 12345678.9; 1.5; .1234567; .12345678\n"},
		{name: "literal_write", want: "1234567.89", src: "OPEN \"t.txt\" FOR OUTPUT AS #1\nWRITE #1, 1234567.89\nCLOSE #1\nOPEN \"t.txt\" FOR INPUT AS #1\nLINE INPUT #1, A$\nPRINT A$\n"},
		{name: "const_type", want: "3.14159265358979 6.28318530717958 123456789", src: "CONST PI = 3.14159265358979#\nR# = PI * 2\nPRINT PI; R#\nCONST BIG = 123456789\nPRINT BIG\n"},
		{name: "const_expression", want: "6 40000 3 10 10", src: "CONST A = 2 * 3, B = 200 * 200, C = A / 2, N = 10\nPRINT A; B; C\nCALL S(N)\nPRINT N\nSUB S(X)\nPRINT X\nX = 1\nEND SUB\n"},
		{name: "cint_ok", want: "3 70000", src: "PRINT CINT(2.7); CLNG(70000.2)\n"},
		{name: "read_rounds", want: "3 70001 2", src: "READ A%, B&, C%\nPRINT A%; B&; C%\nDATA 2.7, 70000.6, \"1.6\"\n"},
		{name: "hex", want: "-1 32767 65535 65536 -1 -1 255 1", src: "PRINT &HFFFF; &H7FFF; &HFFFF&; &H10000; &HFFFFFFFF; &O177777; &HFF; -&HFFFF\n"},
		{name: "index_rounds", want: "8 8 9", src: "DIM A(5), B(3 TO 5)\nA(3) = 8: I = 2.7\nPRINT A(I); A(2.7)\nB(4) = 9: J# = 3.6: PRINT B(J#)\n"},
		{name: "on_rounds", want: "two sub", src: "X = 1.6\nON X GOTO L1, L2\nL1: PRINT \"one\": END\nL2: PRINT \"two\"\nON X GOSUB S1, S2\nEND\nS1: PRINT \"no\": RETURN\nS2: PRINT \"sub\": RETURN\n"},
		{name: "count_rounds", want: "abc def cde *** [   ] B def", src: "N = 2.7: S$ = \"abcdef\"\nPRINT LEFT$(S$, N); \" \"; RIGHT$(S$, N); \" \"; MID$(S$, N, N); \" \"; STRING$(N, \"*\"); \" [\"; SPACE$(N); \"] \"; CHR$(65.6); \" \"; RIGHT$(S$, 2.7)\n"},
	})
}

// Values that do not fit, and an index outside an array.
func TestBehaviourTypesErrors(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"negative_index", "DIM A(3)\nPRINT A(-1)\n", "Subscript out of range"},
		{"negative_index_sum", "DIM A(3)\nPRINT A(1 - 2)\n", "Subscript out of range"},
		{"below_lower_bound", "DIM A(5 TO 9)\nA(4) = 1\n", "Subscript out of range"},
		{"cint", "PRINT CINT(40000)\n", "Overflow"},
		{"clng", "PRINT CLNG(3000000000)\n", "Overflow"},
		{"read", "READ A%\nDATA 40000\n", "Overflow"},
		{"const", "CONST K% = 40000\nPRINT K%\n", "Overflow"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, stderr, code := execBasic(t, buildBasic(t, tc.src+"PRINT \"no error\"\n"), "")
			if code == 0 || !strings.Contains(stderr, tc.want) {
				t.Errorf("exit code %d, stderr %.300q, want %q", code, stderr, tc.want)
			}
		})
	}
}
