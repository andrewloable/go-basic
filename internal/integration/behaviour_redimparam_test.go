package integration

import (
	"strings"
	"testing"
)

func TestBehaviourRedimParam(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "redim_reaches_caller", want: "20 9", src: "REDIM A(3)\nCALL S(A())\nPRINT UBOUND(A); A(20)\nSUB S(B())\nREDIM B(20)\nB(20) = 9\nEND SUB\n"},
		{name: "redim_passed_on", want: "20 9 1", src: "REDIM A(3)\nCALL S(A())\nPRINT UBOUND(A); A(20); A(1)\nSUB S(B())\nCALL T(B())\nB(1) = 1\nEND SUB\nSUB T(C())\nREDIM C(20)\nC(20) = 9\nEND SUB\n"},
		{name: "redim_recursive", want: "3 7", src: "REDIM A(1)\nCALL S(A(), 1)\nPRINT UBOUND(A); A(3)\nSUB S(B(), N)\nREDIM B(N)\nIF N < 3 THEN CALL S(B(), N + 1) ELSE B(N) = 7\nEND SUB\n"},
		{name: "redim_lower", want: "5 9 4", src: "REDIM A(3)\nCALL S(A())\nPRINT LBOUND(A); UBOUND(A); A(6)\nSUB S(B())\nREDIM B(5 TO 9)\nB(6) = 4\nEND SUB\n"},
		{name: "redim_lower_const_bounds", want: "2 4 5 9 4", src: "REDIM A(2 TO 4)\nPRINT LBOUND(A); UBOUND(A)\nCALL S(A())\nPRINT LBOUND(A); UBOUND(A); A(6)\nSUB S(B())\nREDIM B(5 TO 9)\nB(6) = 4\nEND SUB\n"},
		{name: "redim_lower_shared", want: "5 9 4", src: "DIM SHARED A(3)\nCALL S(A())\nCALL P\nSUB S(B())\nREDIM B(5 TO 9)\nB(6) = 4\nEND SUB\nSUB P\nPRINT LBOUND(A); UBOUND(A); A(6)\nEND SUB\n"},
		{name: "redim_lower_in_sub", want: "5 9 4", src: "CALL M\nSUB M\nREDIM L(2)\nCALL T(L())\nPRINT LBOUND(L); UBOUND(L); L(6)\nEND SUB\nSUB T(C())\nCALL S(C())\nEND SUB\nSUB S(B())\nREDIM B(5 TO 9)\nB(6) = 4\nEND SUB\n"},
		{name: "redim_lower_option_base", want: "1 10 5 9", src: "OPTION BASE 1\nA(2) = 1\nPRINT LBOUND(A); UBOUND(A)\nCALL S(A())\nPRINT LBOUND(A); UBOUND(A)\nSUB S(B())\nREDIM B(5 TO 9)\nEND SUB\n"},
		{name: "redim_2d", want: "4 5 8", src: "REDIM A(1, 1)\nCALL S(A())\nPRINT UBOUND(A, 1); UBOUND(A, 2); A(4, 5)\nSUB S(B())\nCALL T(B())\nEND SUB\nSUB T(C())\nREDIM C(4, 5)\nC(4, 5) = 8\nEND SUB\n"},
		{name: "redim_2d_no_access", want: "4 5 0", src: "REDIM A(1, 1)\nCALL S(A())\nPRINT UBOUND(A, 1); UBOUND(A, 2); A(4, 5)\nSUB S(B())\nREDIM B(4, 5)\nEND SUB\n"},
		{name: "redim_2d_lower", want: "2 6 8", src: "REDIM A(1, 1)\nCALL S(A())\nPRINT LBOUND(A, 1); UBOUND(A, 2); A(3, 5)\nSUB S(B())\nREDIM B(2 TO 4, 5 TO 6)\nB(3, 5) = 8\nEND SUB\n"},
		{name: "redim_string", want: "6 hello", src: "REDIM A$(2)\nCALL S(A$())\nPRINT UBOUND(A$); A$(6)\nSUB S(B$())\nREDIM B$(6)\nB$(6) = \"hello\"\nEND SUB\n"},
		{name: "redim_function", want: "12 12 3", src: "REDIM A(3)\nPRINT F(A())\nPRINT UBOUND(A); A(12)\nFUNCTION F(B())\nREDIM B(12)\nB(12) = 3\nF = UBOUND(B)\nEND FUNCTION\n"},
		{name: "redim_static_sub", want: "7 1 7 2", src: "REDIM A(3)\nCALL S(A())\nPRINT UBOUND(A); A(7)\nCALL S(A())\nPRINT UBOUND(A); A(7)\nSUB S(B()) STATIC\nN = N + 1\nREDIM B(7)\nB(7) = N\nEND SUB\n"},
		{name: "redim_exit_sub", want: "8", src: "REDIM A(3)\nCALL S(A())\nPRINT UBOUND(A)\nSUB S(B())\nREDIM B(8)\nIF UBOUND(B) = 8 THEN EXIT SUB\nREDIM B(9)\nEND SUB\n"},
		{name: "redim_scalar_same_name", want: "3 8 2", src: "A = 3\nREDIM A(3)\nCALL S(A())\nPRINT A; UBOUND(A); A(8)\nSUB S(B())\nB = 2\nREDIM B(8)\nB(8) = B\nEND SUB\n"},
		{name: "erase_then_redim", want: "9 0 5", src: "REDIM A(3)\nA(1) = 5\nCALL S(A())\nREDIM A(9)\nA(9) = 5\nPRINT UBOUND(A); A(1); A(9)\nSUB S(B())\nERASE B\nEND SUB\n"},
		{name: "erase_2d_then_redim", want: "2 0", src: "REDIM A(3, 3)\nA(1, 1) = 5\nCALL S(A())\nREDIM A(2, 2)\nPRINT UBOUND(A, 2); A(1, 1)\nSUB S(B())\nERASE B\nEND SUB\n"},
		{name: "redim_then_error", vmSkip: vmNoOnError, want: "11 20 9", src: "ON ERROR GOTO H\nREDIM A(3)\nZ = 0\nCALL S(A(), Z)\nPRINT UBOUND(A); A(20)\nEND\nH:\nPRINT ERR\nRESUME NEXT\nSUB S(B(), Z)\nREDIM B(20)\nB(20) = 9\nX = 1 \\ Z\nEND SUB\n"},
		// The write-back must not undo a REDIM under the SHARED name.
		{name: "redim_shared_name", want: "30 6", src: "DIM SHARED A(3)\nCALL S(A(), 0)\nPRINT UBOUND(A); A(30)\nSUB S(B(), N)\nIF N THEN REDIM B(20)\nREDIM A(30)\nA(30) = 6\nEND SUB\n"},
	})
}

// ERASE of a parameter frees a dynamic array of the caller.
func TestEraseDynamicParam(t *testing.T) {
	src := "REDIM A(3)\nA(1) = 5\nCALL S(A())\nPRINT A(1)\nSUB S(B())\nERASE B\nEND SUB\n"
	if out, _, code := execBasic(t, buildBasic(t, src), ""); code == 0 {
		t.Errorf("no error, output %q", out)
	}
}

// An array parameter that is not replaced stays a slice.
func TestArrayParamStaysSlice(t *testing.T) {
	goSrc, _, _, err := transpile("DIM A(3)\nCALL S(A())\nSUB S(B())\nB(1) = 2\nERASE B\nEND SUB\n")
	if err != nil || !strings.Contains(goSrc, "func S(B []float32) {\n\tclear") && !strings.Contains(goSrc, "func S(B []float32) {\n\tB[") {
		t.Errorf("error %v, generated:\n%s", err, goSrc)
	}
}
