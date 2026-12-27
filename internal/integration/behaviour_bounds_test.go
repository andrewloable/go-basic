package integration

import (
	"strings"
	"testing"
)

func TestBehaviourBounds(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "neg_lower", want: "9 -5 5", src: "DIM A(-5 TO 5)\nA(-3) = 9\nPRINT A(-3); LBOUND(A); UBOUND(A)\n"},
		{name: "lower_2d", want: "8 4", src: "DIM G(1 TO 2, 3 TO 4)\nG(2,3) = 8\nPRINT G(2,3); UBOUND(G,2)\n"},
		{name: "option_base", want: "1 3", src: "OPTION BASE 1\nDIM A(3)\nPRINT LBOUND(A); UBOUND(A)\n"},
		{name: "option_base_explicit", want: "0 1 -1", src: "OPTION BASE 1\nDIM A(0 TO 3), B(-1 TO 1, 5)\nPRINT LBOUND(A); LBOUND(B,2); LBOUND(B)\n"},
		{name: "ubound_default", want: "7", src: "DIM A(7)\nPRINT UBOUND(A)\n"},
		{name: "ubound_parens", want: "7 8", src: "DIM A%(7)\nPRINT UBOUND(A%()); UBOUND(A%) + 1\n"},
		{name: "ubound_first_use", want: "10 0", src: "X = UBOUND(A)\nA(3) = 1\nPRINT X; LBOUND(A)\n"},
		{name: "ubound_variable_dim", want: "1 2 3 4", src: "DIM G(1 TO 2, 3 TO 4)\nFOR D% = 1 TO 2\nPRINT LBOUND(G,D%); UBOUND(G,D%)\nNEXT\n"},
		{name: "ubound_scalar_same_name", want: "3 7", src: "A = 3\nDIM A(7)\nPRINT A; UBOUND(A)\n"},
		{name: "variable_lower", want: "4 5 2 8", src: "N = 2\nDIM A(N TO 8)\nN = 5\nA(3) = 4\nA(8) = 5\nPRINT A(3); A(8); LBOUND(A); UBOUND(A)\n"},
		{name: "const_lower", want: "4 -2", src: "CONST LO = -2\nDIM A(LO TO 2)\nA(-1) = 4\nPRINT A(-1); LBOUND(A)\n"},
		{name: "redim_other_lower", want: "1 3 7 0 10 12", src: "REDIM A(1 TO 3)\nPRINT LBOUND(A); UBOUND(A)\nREDIM A(5)\nA(0) = 7\nPRINT A(0); LBOUND(A)\nREDIM A(10 TO UBOUND(A) + 7)\nPRINT LBOUND(A); UBOUND(A)\n"},
		{name: "redim_2d_old_bounds", want: "3 5", src: "REDIM A(2, 4)\nREDIM A(UBOUND(A,1) + 1, UBOUND(A,2) + 1)\nPRINT UBOUND(A,1); UBOUND(A,2)\n"},
		{name: "lower_shared", want: "4 5 -5", src: "DIM SHARED A(-5 TO 5)\nA(-5) = 4\nCALL S\nPRINT A(5)\nPRINT LBOUND(A)\nSUB S\nPRINT A(-5)\nA(5) = 5\nEND SUB\n"},
		{name: "lower_local", want: "3 7 9", src: "DIM A(9)\nCALL S\nA(9) = 9\nPRINT A(9)\nSUB S\nDIM A(5 TO 7)\nA(7) = 3\nPRINT A(7); UBOUND(A)\nEND SUB\n"},
		{name: "lower_redim_in_sub", want: "2 6 4", src: "REDIM A(3)\nCALL S\nPRINT LBOUND(A); UBOUND(A); A(3)\nSUB S\nSHARED A()\nREDIM A(2 TO 6)\nA(3) = 4\nEND SUB\n"},
		{name: "lower_deffn", want: "4 12", src: "DIM A(10 TO 12)\nA(11) = 4\nDEF FNA(X) = A(X)\nDEF FNB(X) = UBOUND(A)\nPRINT FNA(11); FNB(0)\n"},
		{name: "ubound_param", want: "4 3", src: "DIM A(4)\nCALL S(A())\nSUB S(M())\nPRINT UBOUND(M); UBOUND(M) - 1\nEND SUB\n"},
		{name: "ubound_param_2d", want: "2 4", src: "DIM A(2,4)\nCALL S(A())\nSUB S(M())\nPRINT UBOUND(M,1); UBOUND(M,2)\nEND SUB\n"},
		{name: "lower_param", want: "6 -5 5 8 7", src: "DIM A(-5 TO 5), B(3)\nA(-3) = 6\nB(2) = 8\nCALL S(A(), -3)\nPRINT B(2); A(5)\nSUB S(M(), I)\nPRINT M(I); LBOUND(M); UBOUND(M)\nCALL T(M())\nEND SUB\nSUB T(N())\nN(5) = 7\nEND SUB\n"},
		{name: "lower_param_mixed", want: "6 1 8 0 3 1", src: "DIM A(1 TO 2, 3 TO 4) AS INTEGER, B(2, 2) AS INTEGER\nA(2,3) = 6\nB(2,1) = 8\nPRINT F(A(), 2, 3); LBOUND(A)\nPRINT F(B(), 2, 1); LBOUND(B)\nPRINT LBOUND(A,2); F(B(), 2, 1) / 8\nFUNCTION F(M() AS INTEGER, I, J)\nF = M(I, J)\nEND FUNCTION\n"},
		{name: "lower_param_option_base", want: "1 1 3 -2", src: "OPTION BASE 1\nDIM A(3), B(-2 TO 2)\nA(1) = 1\nCALL S(A(), 1)\nPRINT LBOUND(B)\nSUB S(M(), I)\nPRINT M(I); LBOUND(M); UBOUND(M)\nEND SUB\n"},
		{name: "lower_read_input", want: "3 4", src: "DIM A(-2 TO -1)\nREAD A(-2), A(-1)\nPRINT A(-2); A(-1)\nDATA 3, 4\n"},
		{name: "lower_sprite", vmSkip: vmNoGraphics, want: "3", src: "SCREEN 9\nPSET (1,1), 3\nDIM A%(10 TO 200)\nGET (0,0)-(3,3), A%(20)\nPUT (20,20), A%(20), PSET\nPRINT POINT(21,21)\n"},
	})
}

func TestBehaviourEraseClear(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "erase_static", want: "0 4 empty 0", src: "DIM A(3), S$(2), G(2, 1 TO 2)\nA(1) = 5: S$(1) = \"x\": G(2,2) = 3\nERASE A, S$, G\nPRINT A(1)\nA(1) = 4\nPRINT A(1)\nIF S$(1) = \"\" THEN PRINT \"empty\"\nPRINT G(2,2)\n"},
		{name: "erase_implicit", want: "0", src: "A(1) = 5\nERASE A\nPRINT A(1)\n"},
		{name: "erase_const_bound", want: "0", src: "CONST N = 3\nDIM A(N)\nA(1) = 5\nERASE A\nPRINT A(1)\n"},
		{name: "erase_dynamic", want: "0 9", src: "REDIM A(3)\nA(1) = 5\nERASE A\nREDIM A(9)\nPRINT A(1); UBOUND(A)\n"},
		{name: "erase_param", want: "0", src: "DIM A(3)\nA(1) = 5\nCALL S(A())\nPRINT A(1)\nSUB S(M())\nERASE M\nEND SUB\n"},
		{name: "clear_all", want: "0 empty 0 0 0 7", src: "CONST K = 7\nDIM A(3)\nDIM SHARED G%(2,2)\nX = 1: S$ = \"x\": A(1) = 2: G%(1,1) = 3\nINCR Z%\nCLEAR\nPRINT X\nIF S$ = \"\" THEN PRINT \"empty\"\nPRINT A(1); G%(1,1); Z%; K\n"},
		{name: "clear_later_variable", want: "0 done", src: "GOTO B\nA:\nCLEAR\nPRINT Q%\nPRINT \"done\"\nEND\nB:\nINCR Q%, 5\nGOTO A\n"},
		{name: "clear_record", want: "0", src: "TYPE T\nN AS INTEGER\nEND TYPE\nDIM P(2) AS T\nP(1).N = 4\nCLEAR\nPRINT P(1).N\n"},
	})
}

func TestBoundsErrors(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"dimension", "DIM A(3)\nPRINT UBOUND(A, 2)\n", "line 2: UBOUND: array A has no dimension 2"},
	} {
		if _, _, _, err := transpile(tc.src); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got error %v, want %q", tc.name, err, tc.want)
		}
	}
}

// A dynamic array does not exist between ERASE and REDIM.
func TestEraseDynamicArray(t *testing.T) {
	for name, dim := range map[string]string{
		"redim": "REDIM A(3)\n", "meta": "$DYNAMIC\nDIM A(3)\n", "dim_dynamic": "DIM DYNAMIC A(3)\n", "variable_bound": "N = 3\nDIM A(N)\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if out, _, code := execBasic(t, buildBasic(t, dim+"A(1) = 5\nERASE A\nPRINT A(1)\n"), ""); code == 0 {
				t.Errorf("no error, output %q", out)
			}
		})
	}
}
