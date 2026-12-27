package integration

import (
	"strings"
	"testing"
)

func TestBehaviourFix7(t *testing.T) {
	const typeT = "TYPE T\nF AS STRING * N\nEND TYPE\nDIM SHARED P AS T\n"
	runBehaviour(t, []behaviourCase{
		// The n of STRING * n is that of the declaration.
		{name: "fixed_const_param", want: "[abc]", src: "CONST N = 2.7\n" + typeT + "CALL S(5)\nSUB S(N)\nP.F = \"abcdef\"\nPRINT \"[\"; P.F; \"]\"\nEND SUB\n"},
		{name: "fixed_const_local_dim", want: "[abc]", src: "CONST N = 2.7\n" + typeT + "CALL S\nSUB S\nDIM N AS INTEGER\nN = 5\nP.F = \"abcdef\"\nPRINT \"[\"; P.F; \"]\"\nEND SUB\n"},
		{name: "fixed_const_local_const", want: "[abc] 3", src: "CONST N = 2.7\n" + typeT + "CALL S\nSUB S\nCONST N = 5\nP.F = \"abcdef\"\nPRINT \"[\"; P.F; \"]\"; LEN(P)\nEND SUB\n"},
		{name: "fixed_const_variable", want: "[abc][xyz]", src: "CONST N = 3\nDIM SHARED P AS STRING * N, A(2) AS STRING * N\nCALL S(5)\nSUB S(N)\nP = \"abcdef\"\nA(1) = \"xyzxyz\"\nPRINT \"[\"; P; \"][\"; A(1); \"]\"\nEND SUB\n"},
		{name: "fixed_const_own_scope", want: "[abcde][abc]", src: "CONST N = 3\nDIM Q AS STRING * N\nQ = \"abcdef\"\nCALL S\nPRINT \"[\"; Q; \"]\"\nSUB S\nCONST N = 5\nDIM Q AS STRING * N\nQ = \"abcdef\"\nPRINT \"[\"; Q; \"]\";\nEND SUB\n"},
		{name: "fixed_const_def_fn", want: "[abc] 5", src: "CONST N = 3\nDIM Q AS STRING * N\nDEF FNA(N)\nQ = \"abcdef\"\nFNA = N\nEND DEF\nX = FNA(5)\nPRINT \"[\"; Q; \"]\"; X\n"},
		{name: "fixed_const_erase_clear", want: "[   ][   ]", src: "CONST N = 3\nDIM SHARED A(2) AS STRING * N\nCALL S(5)\nSUB S(N)\nA(1) = \"abc\"\nERASE A\nPRINT \"[\"; A(1); \"][\"; A(2); \"]\"\nEND SUB\n"},

		// Constants of the main program have their value from the start.
		{name: "const_before_line", want: "5 ab", src: "CALL S\nCONST N = 5\nCONST M$ = \"ab\"\nSUB S\nPRINT N; M$\nEND SUB\n"},
		{name: "const_sub_first", want: "7", src: "SUB S\nPRINT N\nEND SUB\nCALL S\nCONST K = 5, N = K + 2\n"},

		// REDIM of a parameter is seen at once under every name of the array.
		{name: "redim_shared_alias", want: "8 9 5 8 9", src: "REDIM SHARED A(3)\nCALL S(A(), 5)\nPRINT UBOUND(A); A(1); A(2)\nSUB S(B(), N)\nREDIM B(N)\nB(1) = 8\nA(2) = 9\nPRINT A(1); B(2);\nEND SUB\n"},
		{name: "redim_shared_name_alias", want: "6 4 4", src: "REDIM SHARED A(3)\nCALL S(A())\nSUB S(B())\nIF UBOUND(B) = 0 THEN REDIM B(1)\nREDIM A(6)\nA(5) = 4\nPRINT UBOUND(B); B(5); A(5)\nEND SUB\n"},
		{name: "redim_two_params", want: "7 3 3", src: "REDIM A(3)\nCALL S(A(), A())\nSUB S(B(), C())\nREDIM B(7)\nIF UBOUND(C) = 99 THEN REDIM C(1)\nB(6) = 3\nPRINT UBOUND(C); C(6); B(6)\nEND SUB\n"},
		{name: "redim_alias_lower", want: "5 9 4 5 4", src: "REDIM SHARED A(3)\nCALL S(A())\nPRINT LBOUND(A); A(6)\nSUB S(B())\nREDIM B(5 TO 9)\nB(6) = 4\nPRINT LBOUND(A); UBOUND(A); A(6);\nEND SUB\n"},
		{name: "redim_alias_2d_string", want: "[   ][abc] 4", src: "REDIM SHARED A(1, 1) AS STRING\nCALL S(A())\nPRINT UBOUND(A, 2)\nSUB S(B() AS STRING)\nREDIM B(3, 4) AS STRING\nB(2, 3) = \"   \"\nA(3, 4) = \"abc\"\nPRINT \"[\"; A(2, 3); \"][\"; B(3, 4); \"]\";\nEND SUB\n"},
		{name: "redim_alias_handler", vmSkip: vmNoOnError, want: "20 9 done", src: "ON ERROR GOTO H\nREDIM A(3)\nCALL S(A(), 0)\nPRINT \"done\"\nEND\nH:\nPRINT UBOUND(A); A(20);\nRESUME NEXT\nSUB S(B(), Z)\nREDIM B(20)\nB(20) = 9\nX = 1 \\ Z\nEND SUB\n"},

		// OPTION BASE 1.
		{name: "base1_lbound_in_sub", want: "1 10 1 2 4", src: "OPTION BASE 1\nDIM B(2 TO 4)\nA(2) = 1\nCALL S(A())\nPRINT LBOUND(A);\nCALL S(B())\nSUB S(C())\nPRINT LBOUND(C); UBOUND(C);\nEND SUB\n"},
		{name: "base1_values", want: "1 10 1 3 7 8 6", src: "OPTION BASE 1\nDIM D(3), M(2, 3)\nA(1) = 7\nM(2, 3) = 8\nCALL S(D())\nPRINT LBOUND(A); UBOUND(A); LBOUND(M, 2); UBOUND(M, 2); A(1); M(2, 3); D(3)\nSUB S(C())\nC(3) = 6\nEND SUB\n"},
		{name: "base1_error_9", vmSkip: vmNoOnError, want: "9 9 9 9 ok", src: "OPTION BASE 1\nON ERROR GOTO H\nDIM D(3), M(2, 2)\nA(0) = 3\nD(0) = 3\nM(1, 0) = 3\nCALL S(D())\nPRINT \"ok\"\nEND\nH:\nPRINT ERR;\nRESUME NEXT\nSUB S(C())\nC(0) = 1\nEND SUB\n"},
		{name: "base1_graphics", vmSkip: vmNoGraphics, want: "9 9 ok 5", src: "OPTION BASE 1\nON ERROR GOTO H\nSCREEN 13\nDIM A%(50)\nPSET (1, 1), 5\nGET (1, 1)-(2, 2), A%(0)\nPUT (5, 5), A%(0)\nGET (1, 1)-(2, 2), A%(3)\nPUT (10, 10), A%(3), PSET\nPRINT \"ok\"; POINT(10, 10)\nEND\nH:\nPRINT ERR;\nRESUME NEXT\n"},

		// The bound of a DIM is constant only if the name is a constant there.
		{name: "erase_dynamic_param_bound", vmSkip: vmNoOnError, want: "9 ok", src: "ON ERROR GOTO H\nCONST N = 10\nCALL S(4)\nPRINT \"ok\"\nEND\nH:\nPRINT ERR;\nRESUME NEXT\nSUB S(N)\nDIM A(N)\nERASE A\nA(1) = 5\nEND SUB\n"},
		{name: "erase_static_const_bound", want: "0 5", src: "CONST N = 10\nCALL S\nSUB S\nDIM A(N)\nA(1) = 3\nERASE A\nPRINT A(1);\nA(1) = 5\nPRINT A(1)\nEND SUB\nSUB T\nCONST K = 2\nEND SUB\n"},
		{name: "clear_name_of_other_const", want: "0", src: "N = 4\nCLEAR\nPRINT N\nSUB S\nCONST N = 10\nPRINT N\nEND SUB\n"},

		// An argument that is passed twice, also with another type.
		{name: "element_twice_converted", want: "3", src: "DIM A%(2)\nA%(1) = 1\nCALL S(A%(1), A%(1))\nPRINT A%(1)\nSUB S(X, Y)\nX = X + 1\nY = Y + 1\nEND SUB\n"},
		{name: "element_twice_index", want: "3 11", src: "DIM A%(2)\nA%(1) = 1: A%(2) = 10: I = 1: J = 1\nCALL S(A%(I), A%(J))\nJ = 2\nCALL S(A%(2), A%(3 - J))\nPRINT A%(1) - 1; A%(2)\nSUB S(X, Y)\nX = X + 1\nY = Y + 1\nEND SUB\n"},
		{name: "field_twice_converted", want: "3", src: "TYPE T\nN AS INTEGER\nEND TYPE\nDIM R(2) AS T\nR(1).N = 1\nCALL S(R(1).N, R(1).N)\nPRINT R(1).N\nSUB S(X, Y)\nX = X + 1\nY = Y + 1\nEND SUB\n"},

		// A STRING * n variable keeps its length while a procedure has it as parameter.
		{name: "fixed_shared_and_param", want: "3 6 [new]", src: "DIM SHARED P AS STRING * 3\nP = \"old\"\nCALL S(P)\nPRINT \"[\"; P; \"]\"\nSUB S(A$)\nA$ = \"newest\"\nPRINT LEN(P); LEN(A$);\nEND SUB\n"},
		{name: "fixed_twice", want: "6 [abc]", src: "DIM P AS STRING * 3\nCALL S(P, P)\nPRINT \"[\"; P; \"]\"\nSUB S(A$, B$)\nA$ = \"abcdef\"\nPRINT LEN(B$);\nIF LEN(B$) = 99 THEN B$ = \"\"\nEND SUB\n"},
		{name: "fixed_param_unchanged", want: "[xyz]", src: "DIM SHARED P AS STRING * 3\nCALL S(P, 0)\nPRINT \"[\"; P; \"]\"\nSUB S(A$, N)\nIF N THEN A$ = \"abc\"\nP = \"xyz\"\nEND SUB\n"},

		// Operands from left to right.
		{name: "order_by_ref", want: "12", src: "X = 1\nPRINT X + F(X) + X\nFUNCTION F(A)\nA = 10\nF = 1\nEND FUNCTION\n"},
		{name: "order_shared", want: "12 -1", src: "X = 1\nPRINT X + F + X;\nX = 1\nPRINT X = F\nFUNCTION F\nSHARED X\nX = 10\nF = 1\nEND FUNCTION\n"},
		{name: "order_def_fn", want: "12", src: "DEF FNF(A)\nX = 10\nFNF = A\nEND DEF\nX = 1\nPRINT X + FNF(1) + X\n"},
		{name: "order_nested", want: "12", src: "DIM SHARED X\nX = 1\nPRINT X + F(1) + X\nFUNCTION F(A)\nCALL S\nF = A\nEND FUNCTION\nSUB S\nCALL T(X)\nEND SUB\nSUB T(Q)\nQ = 10\nEND SUB\n"},
		{name: "order_element", want: "12 12", src: "DIM A(3)\nA(1) = 1\nPRINT A(1) + F(A(1)) + A(1);\nA(1) = 1\nPRINT A(1) + G(A()) + A(1)\nFUNCTION F(Q)\nQ = 10\nF = 1\nEND FUNCTION\nFUNCTION G(B())\nB(1) = 10\nG = 1\nEND FUNCTION\n"},
		{name: "order_string", want: "abc", src: "A$ = \"a\"\nPRINT A$ + F$(A$) + A$\nFUNCTION F$(Q$)\nQ$ = \"c\"\nF$ = \"b\"\nEND FUNCTION\n"},
		{name: "order_argument", want: "ab 1 10 10 0", src: "A$ = \"abcd\": N = 2: X = 1\nPRINT LEFT$(A$, F(A$, N)); G(X, H(X), X)\nFUNCTION F(Q$, N)\nQ$ = \"xyz\"\nF = N\nEND FUNCTION\nFUNCTION H(Q)\nQ = 10\nH = 10\nEND FUNCTION\nFUNCTION G(BYVAL A, BYVAL B, BYVAL C)\nPRINT A; B; C;\nEND FUNCTION\n"},
		{name: "order_param_alias", want: "12", src: "DIM SHARED G\nG = 1\nCALL S(G)\nSUB S(X)\nIF X = 99 THEN X = 1\nPRINT X + F + X\nEND SUB\nFUNCTION F\nG = 10\nF = 1\nEND FUNCTION\n"},

		// An index is evaluated once.
		{name: "mid_index_once", want: "xb 1", src: "DIM A$(2)\nA$(1) = \"ab\"\nMID$(A$(F(1)), 1, 1) = \"x\"\nPRINT A$(1); C\nFUNCTION F(N)\nSHARED C\nC = C + 1\nF = N\nEND FUNCTION\n"},
		{name: "swap_index_once", want: "2 1 1", src: "DIM A(2)\nA(1) = 1: B = 2\nSWAP A(F(1)), B\nPRINT A(1); B; C\nFUNCTION F(N)\nSHARED C\nC = C + 1\nF = N\nEND FUNCTION\n"},

		// The sequence of RND.
		{name: "rnd_start", want: ".7055475 .533424 .5795186 .5795186", src: "PRINT RND; RND(1); RND; RND(0)\n"},
		{name: "rnd_negative", want: "-1 0", src: "A = RND(-3): B = RND\nC = RND(-3): D = RND\nPRINT A = C AND B = D; RND(-4) = A\n"},
		{name: "randomize_keeps_low_byte", want: "0", src: "RANDOMIZE 5\nA = RND\nRANDOMIZE 5\nPRINT A = RND\n"},

		// The rest of the VM.
		{name: "vm_no_dim_ref", want: "1 5 0 3", src: "INCR A(1)\nPRINT A(1);\nB(2) = 5\nSWAP B(1), B(2)\nPRINT B(1); B(2);\nCALL S(C(4))\nPRINT C(4)\nSUB S(X)\nX = 3\nEND SUB\n"},
		{name: "vm_no_dim_ref_first", want: "0 7", src: "SWAP B(1), B(2)\nPRINT B(1);\nCALL S(C$(4))\nPRINT C$(4)\nSUB S(X$)\nX$ = X$ + \"7\"\nEND SUB\n"},
		{name: "vm_array_and_scalar_record", want: "1 2 3 abc [xy  ]", src: "TYPE T\nN AS INTEGER\nEND TYPE\nTYPE U\nN AS STRING * 3\nEND TYPE\nDIM P AS T, P(2) AS U, Q(2) AS INTEGER, S(1) AS STRING * 4\nP.N = 1.2\nP(1).N = \"abcdef\"\nQ(1) = 2.2\nQ = 3.5\nS = 2.5\nS(1) = \"xy\"\nPRINT P.N; Q(1); Q - .5; P(1).N; \" [\"; S(1); \"]\"\n"},
		{name: "vm_len_record", want: "22 22", src: "TYPE I\nA AS INTEGER\nB AS LONG\nEND TYPE\nTYPE T\nX AS I\nS AS SINGLE\nD AS DOUBLE\nF AS STRING * 4\nEND TYPE\nDIM P AS T, R(2) AS T\nPRINT LEN(P); LEN(R(1))\n"},
		{name: "vm_line_input_number", want: "42 1.5", src: "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT #1, \"42\"\nPRINT #1, \"1.5\"\nCLOSE #1\nOPEN \"t.txt\" FOR INPUT AS #1\nLINE INPUT #1, A%\nLINE INPUT #1, B\nPRINT A%; B\n"},
		{name: "vm_erase_record", want: "[   ] 0", src: "TYPE T\nS AS STRING * 3\nN AS INTEGER\nEND TYPE\nDIM R(2) AS T\nR(1).S = \"abc\": R(1).N = 4\nERASE R\nPRINT \"[\"; R(1).S; \"]\"; R(1).N\n"},
	})
}

// RANDOMIZE n as the first use of the generator gives the same sequence in every
// run, and another n another sequence.
func TestRandomizeRepeats(t *testing.T) {
	src := "INPUT N\nRANDOMIZE N\nPRINT RND; RND\n"
	bin := buildBasic(t, src)
	run := func(n string) string { out, _, _ := execBasic(t, bin, n+"\n"); return out }
	if a, b := run("5"), run("5"); a != b {
		t.Errorf("RANDOMIZE 5 gives %q and %q", a, b)
	}
	if a, b := run("5"), run("6"); a == b {
		t.Errorf("RANDOMIZE 5 and 6 both give %q", a)
	}
}

// Endless recursion ends with a BASIC error, not with a Go stack dump.
func TestEndlessRecursion(t *testing.T) {
	for name, src := range map[string]string{
		"sub":      "PRINT \"start\"\nCALL S(1)\nSUB S(N)\nCALL S(N + 1)\nEND SUB\n",
		"function": "PRINT \"start\"\nPRINT F$(\"a\")\nFUNCTION F$(A$)\nDIM B(20)\nF$ = \"x\" + F$(A$)\nEND FUNCTION\n",
		"gosub":    "PRINT \"start\"\nA:\nGOSUB A\n",
		"trapped":  "ON ERROR GOTO H\nPRINT \"start\"\nCALL S(1)\nEND\nH:\nRESUME NEXT\nSUB S(N)\nCALL S(N + 1)\nEND SUB\n",
	} {
		t.Run(name, func(t *testing.T) {
			out, stderr, code := execBasic(t, buildBasic(t, src), "")
			if code != 1 || norm(out) != "start" || !strings.Contains(stderr, "Error 7: Out of memory") || strings.Contains(stderr, "goroutine") {
				t.Errorf("exit code %d, stdout %q, stderr %.300q", code, out, stderr)
			}
		})
	}
}

// On the VM a parameter of another numeric type is the variable itself. The compiled
// program copies it: see section 25 of docs/turbo-basic.md.
func TestConvertedParamShared(t *testing.T) {
	src := "G% = 1\nCALL S(G%)\nPRINT G%\nSUB S(X)\nSHARED G%\nX = X + 1\nG% = G% + 10\nEND SUB\n"
	if out, err := vmExec(t, src, ""); err != nil || norm(out) != "12" {
		t.Errorf("VM: got %q, error %v, want 12", out, err)
	}
	if out := runBasic(t, src, ""); norm(out) != "2" {
		t.Errorf("compiled: got %q; if the limit is gone, correct the documents", out)
	}
}
