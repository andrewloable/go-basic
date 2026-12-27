package integration

import "testing"

// SUB calls without CALL.
func TestBehaviourSubCall(t *testing.T) {
	const (
		subS = "SUB S (N, A$)\nPRINT N; A$\nEND SUB\n"
		subT = "SUB T (N)\nPRINT N\nEND SUB\n"
	)
	runBehaviour(t, []behaviourCase{
		{name: "subcall_args", want: "2 x end", src: "S 2, \"x\"\nPRINT \"end\"\n" + subS},
		{name: "subcall_paren", want: "2 x", src: "S (2), \"x\"\n" + subS},
		{name: "subcall_paren_expr", want: "10 x 5", src: "S (2 + 3) * 2, \"x\"\nT (5)\n" + subS + subT},
		{name: "subcall_paren_by_value", want: "1 6", src: "X = 1\nU (X)\nPRINT X\nU X\nPRINT X\nSUB U (N)\nN = N + 5\nEND SUB\n"},
		{name: "subcall_new_variable", want: "1 0", src: "T Q + 1\nT (R)\n" + subT},
		{name: "subcall_neg", want: "-1", src: "T -1\n" + subT},
		{name: "subcall_then", want: "2 x", src: "IF 1 THEN S 2, \"x\" ELSE PRINT \"no\"\n" + subS},
		{name: "subcall_else", want: "no 3 y", src: "IF 0 THEN S 2, \"x\" ELSE PRINT \"no\": S 3, \"y\" ' comment\n" + subS},
		{name: "array_assign_still", want: "3", src: "DIM A(3)\nA(2) = 3\nPRINT A(2)\n"},
		{name: "common_shared", want: "9 7", src: "COMMON SHARED A(), B\nDIM A(3)\nA(2) = 4\nB = 5\nCHANGE\nPRINT B\nSUB CHANGE\nPRINT A(2) + B\nB = 7\nEND SUB\n"},
		{name: "shared_array", want: "4", src: "DIM A(3)\nA(2) = 4\nSHOW\nSUB SHOW\nSHARED A()\nPRINT A(2)\nEND SUB\n"},
	})
}
