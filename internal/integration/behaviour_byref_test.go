package integration

import "testing"

// Changes of a parameter reach the variable of the caller.
func TestBehaviourByRef(t *testing.T) {
	const (
		callS = "X = 1\nCALL S(X)\nPRINT X\n"
		subT  = "SUB T(B)\nB = 5\nEND SUB\n"
		file  = "OPEN \"f\" FOR OUTPUT AS #1\nPRINT #1, \"12\"\nPRINT #1, \"a, b\"\nCLOSE #1\nOPEN \"f\" FOR INPUT AS #1\n"
	)
	runBehaviour(t, []behaviourCase{
		{name: "case_else", want: "9", src: callS + "SUB S(A)\nSELECT CASE A\nCASE 2\nCASE ELSE\nA = 9\nEND SELECT\nEND SUB\n"},
		{name: "for_counter", want: "4", src: callS + "SUB S(A)\nFOR A = 1 TO 3\nNEXT A\nEND SUB\n"},
		{name: "for_counter_step", want: "3 2 1 0", src: callS + "SUB S(A)\nFOR A = 3 TO 1 STEP -1\nPRINT A\nNEXT A\nEND SUB\n"},
		{name: "for_counter_on_error", vmSkip: vmNoOnError, want: "4", src: "ON ERROR GOTO H\n" + callS + "END\nH:\nRESUME NEXT\nSUB S(A)\nFOR A = LEN(\"x\") TO 3\nNEXT A\nEND SUB\n"},
		{name: "passed_on_call", want: "5", src: callS + "SUB S(A)\nCALL T(A)\nEND SUB\n" + subT},
		{name: "passed_on_implicit", want: "5", src: callS + "SUB S(A)\nT A\nEND SUB\n" + subT},
		{name: "passed_on_function", want: "7 5", src: callS + "SUB S(A)\nY = F(A)\nPRINT Y\nEND SUB\nFUNCTION F(B)\nB = 5\nF = 7\nEND FUNCTION\n"},
		{name: "passed_on_twice", want: "5", src: callS + "SUB S(A)\nCALL S2(A)\nEND SUB\nSUB S2(C)\nCALL T(C)\nEND SUB\n" + subT},
		{name: "passed_on_in_gosub", want: "5", src: callS + "SUB S(A)\nGOSUB L\nEXIT SUB\nL:\nCALL T(A)\nRETURN\nEND SUB\n" + subT},
		{name: "passed_on_paren", want: "1", src: callS + "SUB S(A)\nCALL T((A))\nEND SUB\n" + subT},
		{name: "recursion", want: "10 6", src: "X = 3\nN = 0\nCALL S(X, N)\nPRINT X; N\nSUB S(A, N)\nIF A = 0 THEN\nA = 10\nEXIT SUB\nEND IF\nN = N + A\nA = A - 1\nCALL S(A, N)\nEND SUB\n"},
		{name: "recursion_only_passes", want: "5", src: "X = 1\nCALL S(X, 3)\nPRINT X\nSUB S(A, N)\nIF N > 0 THEN CALL S(A, N - 1) ELSE CALL T(A)\nEND SUB\n" + subT},
		{name: "input_file", want: "12 a, b", src: file + "CALL S(X, X$)\nPRINT X; X$\nSUB S(A, A$)\nINPUT #1, A\nLINE INPUT #1, A$\nEND SUB\n"},
		{name: "input_line_input", want: "? 4 z", stdin: "4\nz\n", src: "CALL S(X, X$)\nPRINT X; X$\nSUB S(A, A$)\nINPUT A\nLINE INPUT A$\nEND SUB\n"},
		{name: "array_element", want: "5 0", src: "DIM A(3)\nA(1) = 1\nCALL T(A(1))\nPRINT A(1); A(2)\n" + subT},
		{name: "array_element_2d", want: "5 0", src: "DIM A(3, 4)\nI = 2\nCALL T(A(I, I + 1))\nPRINT A(2, 3); A(3, 2)\n" + subT},
		{name: "array_element_other_type", want: "5 0", src: "DIM A%(3)\nCALL T(A%(1))\nPRINT A%(1); A%(2)\n" + subT},
		{name: "array_element_string", want: "xy", src: "DIM A$(3)\nA$(2) = \"x\"\nCALL S(A$(2))\nPRINT A$(2)\nSUB S(B$)\nB$ = B$ + \"y\"\nEND SUB\n"},
		{name: "array_param_element", want: "5", src: "DIM A(3)\nCALL S(A())\nPRINT A(2)\nSUB S(C())\nCALL T(C(2))\nEND SUB\n" + subT},
		{name: "record_field", want: "5 1", src: "TYPE PT\nX AS SINGLE\nY AS INTEGER\nEND TYPE\nDIM P AS PT\nP.X = 1\nP.Y = 1\nCALL T(P.X)\nPRINT P.X; P.Y\n" + subT},
		{name: "record_field_other_type", want: "0 5", src: "TYPE PT\nX AS SINGLE\nY AS INTEGER\nEND TYPE\nDIM P AS PT\nCALL T(P.Y)\nPRINT P.X; P.Y\n" + subT},
		{name: "record_field_passed_on", want: "5", src: "TYPE PT\nX AS SINGLE\nEND TYPE\nDIM P AS PT\nCALL S(P)\nPRINT P.X\nSUB S(Q AS PT)\nCALL T(Q.X)\nEND SUB\n" + subT},
		{name: "function_result", want: "4", src: "PRINT F(3)\nFUNCTION F(N)\nF = N\nCALL Inc1(F)\nEND FUNCTION\nSUB Inc1(A)\nA = A + 1\nEND SUB\n"},
		{name: "shared_before_dim", want: "5", src: "SUB S\nSHARED P\nP = P + 1\nEND SUB\nDIM P AS INTEGER\nP = 4\nCALL S\nPRINT P\n"},
		{name: "group_by_value", want: "1", src: "X = 1\nCALL T((X))\nPRINT X\n" + subT},
		{name: "expression_and_constant", want: "3 1 ok", src: "CONST C = 3\nX = 1\nCALL T(C)\nCALL T(4)\nCALL T(X + 1)\nPRINT C; X; \" ok\"\n" + subT},
		{name: "other_type", want: "5 5 5", src: "N% = 1\nL& = 1\nD# = 1\nCALL T(N%)\nCALL T(L&)\nT D#\nPRINT N%; L&; D#\n" + subT},
		{name: "other_type_rounds", want: "3", src: "CALL S(N%)\nPRINT N%\nSUB S(A)\nA = 2.7\nEND SUB\n"},
		{name: "other_type_function", want: "8 5", src: "N% = 1\nPRINT F(N%) + 1; N%\nFUNCTION F(B)\nB = 5\nF = 7\nEND FUNCTION\n"},
		{name: "other_type_passed_on", want: "5", src: "N% = 1\nCALL S(N%)\nPRINT N%\nSUB S(A%)\nCALL T(A%)\nEND SUB\n" + subT},
		{name: "other_type_unchanged", want: ".123456789012", src: "D# = .123456789012#\nCALL S(D#, 0)\nPRINT D#\nSUB S(A, N)\nIF N THEN A = 1\nEND SUB\n"},
		{name: "function_result_suffix", want: "4", src: "PRINT F%(3)\nFUNCTION F%(N)\nF% = N\nCALL Inc1(F%)\nEND FUNCTION\nSUB Inc1(A)\nA = A + 1\nEND SUB\n"},
		{name: "other_type_on_error", vmSkip: vmNoOnError, want: "err 1 5", src: "ON ERROR GOTO H\nDIM A%(3)\nN% = 1\nCALL S(N%)\nPRINT N%;\nCALL T(A%(1))\nPRINT A%(1)\nEND\nH:\nPRINT \"err\";\nRESUME NEXT\nSUB S(A)\nA = 40000\nEND SUB\n" + subT},
		{name: "static_sub", want: "1 3", src: "N% = 0\nCALL S(N%)\nPRINT N%\nCALL S(N%)\nPRINT N%\nSUB S(A) STATIC\nC = C + 1\nA = A + C\nEND SUB\n"},
		{name: "builtin_by_value", want: "ok", src: "CALL T(TIMER)\nCALL S(DATE$)\nPRINT \"ok\"\nSUB S(A$)\nA$ = \"\"\nEND SUB\n" + subT},
		{name: "nested_calls", want: "5 5 7", src: "N% = 1\nM% = 2\nY = F(N%, F(M%, 0))\nPRINT N%; M%; Y\nFUNCTION F(A, B)\nA = 5\nB = 1\nF = 7\nEND FUNCTION\n"},
		{name: "declared_after", want: "5", src: callS + "SUB S(A)\nCALL T(A)\nEND SUB\n" + subT + "DECLARE SUB T(Q)\n"},
	})
}
