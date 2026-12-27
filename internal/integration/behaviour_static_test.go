package integration

import "testing"

func TestBehaviourStatic(t *testing.T) {
	const calls = "CALL S\nCALL S\nCALL S\n"
	runBehaviour(t, []behaviourCase{
		{name: "static_counter", want: "1 2 3", src: calls + "SUB S\nSTATIC N\nN = N + 1\nPRINT N\nEND SUB\n"},
		{name: "static_two_subs", want: "1 10 2 20", src: "CALL S\nCALL T\nCALL S\nCALL T\n" +
			"SUB S\nSTATIC N\nN = N + 1\nPRINT N\nEND SUB\nSUB T\nSTATIC N\nN = N + 10\nPRINT N\nEND SUB\n"},
		{name: "static_and_local", want: "1 1 2 1 3 1", src: calls + "SUB S\nSTATIC N\nN = N + 1\nM = M + 1\nPRINT N; M\nEND SUB\n"},
		{name: "static_not_main", want: "1 2 3 50", src: "N = 50\n" + calls + "PRINT N\nSUB S\nSTATIC N\nN = N + 1\nPRINT N\nEND SUB\n"},
		{name: "static_hides_shared", want: "1 2 3 50", src: "DIM SHARED N\nN = 50\n" + calls + "PRINT N\nSUB S\nSTATIC N\nN = N + 1\nPRINT N\nEND SUB\n"},
		{name: "static_types", want: "a 1 aa 2 aaa 3", src: calls + "SUB S\nSTATIC A$, N%\nA$ = A$ + \"a\"\nINCR N%\nPRINT A$; N%\nEND SUB\n"},
		{name: "static_function", want: "2 4", src: "PRINT F(2)\nPRINT F(2)\nFUNCTION F(X)\nSTATIC T\nT = T + X\nF = T\nEND FUNCTION\n"},
		{name: "static_recursive", want: "3", src: "CALL S(3)\nSUB S(D)\nSTATIC N\nN = N + 1\nIF D > 1 THEN CALL S(D - 1) ELSE PRINT N\nEND SUB\n"},
		{name: "static_param_by_ref", want: "3 3", src: "CALL S(A)\nCALL S(A)\nPRINT A; A\nSUB S(P)\nSTATIC N\nN = N + 1\nP = P + N\nEND SUB\n"},
		{name: "static_gosub", want: "1 2 3", src: calls + "SUB S\nSTATIC N\nGOSUB F\nPRINT N\nEXIT SUB\nF:\nN = N + 1\nRETURN\nEND SUB\n"},
		{name: "static_array", want: "1 2 3", src: calls + "SUB S\nSTATIC A()\nDIM A(20)\nA(15) = A(15) + 1\nPRINT A(15)\nEND SUB\n"},
		{name: "static_array_implicit", want: "1 2 3", src: calls + "SUB S\nSTATIC A()\nA(5) = A(5) + 1\nPRINT A(5)\nEND SUB\n"},
		{name: "static_array_2d", want: "1 2 3", src: calls + "SUB S STATIC\nDIM A(2,20)\nA(1,15) = A(1,15) + 1\nPRINT A(1,15)\nEND SUB\n"},
		{name: "sub_static", want: "1 2 3", src: calls + "SUB S STATIC\nN = N + 1\nPRINT N\nEND SUB\n"},
		{name: "sub_static_params", want: "2 7", src: "CALL S(2)\nCALL S(5)\nSUB S(X) STATIC\nN = N + X\nPRINT N\nEND SUB\n"},
		{name: "sub_static_local", want: "1 1 2 1 3 1", src: calls + "SUB S STATIC\nLOCAL M\nN = N + 1\nM = M + 1\nPRINT N; M\nEND SUB\n"},
		{name: "sub_static_shared", want: "1 1 2 2 3 3 3", src: calls + "PRINT G\nSUB S STATIC\nSHARED G\nN = N + 1\nG = G + 1\nPRINT N; G\nEND SUB\n"},
		{name: "function_static", want: "1 2", src: "PRINT F\nPRINT F\nFUNCTION F STATIC\nN = N + 1\nF = N\nEND FUNCTION\n"},
		{name: "deffn_static", want: "1 2 0", src: "DEF FNC(X)\nSTATIC N\nN = N + X\nFNC = N\nEND DEF\nPRINT FNC(1)\nPRINT FNC(1); N\n"},
	})
}
