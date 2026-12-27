package integration

import "testing"

// A parameter is another name of the variable of the caller: a procedure that only
// reads it sees a change of the same variable under another name.
func TestBehaviourFinalC(t *testing.T) {
	const (
		typePT = "TYPE PT\nX AS SINGLE\nN AS INTEGER\nEND TYPE\n"
		subT   = "SUB T(C)\nC = 5\nEND SUB\n"
		mOfG   = "SUB M(A)\nG = 7\nPRINT A\nEND SUB\n"
	)
	runBehaviour(t, []behaviourCase{
		{name: "alias_two_params", want: "5 5", src: "X = 1\nCALL M(X, X)\nPRINT X\nSUB M(A, B)\nB = 5\nPRINT A\nEND SUB\n"},
		{name: "alias_dim_shared", want: "7 7", src: "DIM SHARED G\nG = 1\nCALL M(G)\nPRINT G\n" + mOfG},
		{name: "alias_shared", want: "7", src: "G = 1\nCALL M(G)\nSUB M(A)\nSHARED G\nG = 7\nPRINT A\nEND SUB\n"},
		{name: "alias_no_suffix", want: "7", src: "DIM SHARED G AS SINGLE\nG = 1\nCALL M(G)\n" + mOfG},
		{name: "alias_callee_shared", want: "7", src: "DIM SHARED G\nG = 1\nCALL M(G)\nSUB M(A)\nCALL T\nPRINT A\nEND SUB\nSUB T\nG = 7\nEND SUB\n"},
		{name: "alias_callee_param", want: "5", src: "X = 1\nCALL M(X, X)\nSUB M(A, B)\nCALL T(B)\nPRINT A\nEND SUB\n" + subT},
		{name: "alias_callee_global_arg", want: "5", src: "DIM SHARED G\nG = 1\nCALL M(G)\nSUB M(A)\nCALL T(G)\nPRINT A\nEND SUB\n" + subT},
		{name: "alias_passed_through", want: "7", src: "DIM SHARED G\nG = 1\nCALL Q(G)\nSUB Q(B)\nCALL M(B)\nEND SUB\n" + mOfG},
		{name: "alias_function", want: "7", src: "DIM SHARED G\nG = 1\nPRINT F(G)\nFUNCTION F(A)\nG = 7\nF = A\nEND FUNCTION\n"},
		{name: "alias_function_in_expression", want: "8", src: "DIM SHARED G\nG = 1\nCALL M(G)\nSUB M(A)\nPRINT A + F + A\nEND SUB\nFUNCTION F\nG = 7\nF = 0\nEND FUNCTION\n"},
		{name: "alias_def_fn", want: "7", src: "G = 1\nDEF FNS(X)\nG = 7\nFNS = 0\nEND DEF\nCALL M(G)\nSUB M(A)\nSHARED G\nY = FNS(1)\nPRINT A\nEND SUB\n"},
		{name: "alias_string", want: "new new", src: "DIM SHARED G$\nG$ = \"old\"\nCALL M(G$)\nCALL N(G$, G$)\nSUB M(A$)\nG$ = \"new\"\nPRINT A$; \" \";\nEND SUB\nSUB N(A$, B$)\nMID$(B$, 1, 1) = \"n\"\nPRINT A$\nEND SUB\n"},
		{name: "alias_shared_array", want: "7", src: "DIM SHARED G(3)\nG(2) = 1\nCALL M(G(2))\nSUB M(A)\nG(2) = 7\nPRINT A\nEND SUB\n"},
		{name: "alias_array_param", want: "7", src: "DIM G(3)\nG(2) = 1\nCALL M(G(), G(2))\nSUB M(B(), A)\nB(2) = 7\nPRINT A\nEND SUB\n"},
		{name: "alias_for_counter", want: "1 2 3", src: "CALL M(X, X)\nSUB M(A, B)\nFOR B = 1 TO 3\nPRINT A;\nNEXT B\nEND SUB\n"},
		{name: "alias_record", want: "7", src: typePT + "DIM SHARED G AS PT\nG.X = 1\nCALL M(G)\nSUB M(A AS PT)\nG.X = 7\nPRINT A.X\nEND SUB\n"},
		{name: "alias_record_field", want: "7", src: typePT + "DIM SHARED G AS PT\nG.X = 1\nCALL M(G.X)\nSUB M(A)\nG.X = 7\nPRINT A\nEND SUB\n"},
		{name: "alias_field_of_param", want: "5", src: typePT + "DIM G AS PT\nCALL M(G, G.X)\nSUB M(A AS PT, B)\nB = 5\nPRINT A.X\nEND SUB\n"},
		{name: "alias_recursion", want: "2 2", src: "DIM SHARED G\nG = 2\nCALL M(G, 1)\nSUB M(A, N)\nIF N > 0 THEN\nCALL M(A, 0)\nELSE\nG = G * 1\nPRINT A;\nEND IF\nIF N > 0 THEN PRINT A\nEND SUB\n"},
		{name: "no_alias_byval", want: "1", src: "DIM SHARED G\nG = 1\nCALL M(G)\nSUB M(BYVAL A)\nG = 7\nPRINT A\nEND SUB\n"},
		{name: "no_alias_paren", want: "1", src: "DIM SHARED G\nG = 1\nCALL M((G))\n" + mOfG},
		{name: "no_alias_constant", want: "1 2", src: "DIM SHARED G\nCALL M(1)\nCONST C = 2\nCALL M(C)\n" + mOfG},
		{name: "no_alias_local", want: "1", src: "G = 1\nCALL M(G)\nPRINT G\nSUB M(A)\nG = 7\nEND SUB\n"},
	})
}
