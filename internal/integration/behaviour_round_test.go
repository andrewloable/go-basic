package integration

import (
	"fmt"
	"strings"
	"testing"
)

// A fraction is rounded, half to even, where BASIC needs a whole number.
func TestBehaviourRound(t *testing.T) {
	const fill = "DIM A(5)\nFOR I = 0 TO 5\nA(I) = I * 10\nNEXT I\n"
	const open = "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT #1, \"abcdefgh\"\nCLOSE #1\n"
	runBehaviour(t, []behaviourCase{
		{name: "subscript_literal", want: "20 40 30 50", src: fill + "PRINT A(2.5); A(3.5); A(2.7)\nA(1.5) = 50\nPRINT A(2)\n"},
		{name: "subscript_single", want: "30 20 40", src: fill + "X = 2.7\nPRINT A(X)\nX = 2.5\nPRINT A(X)\nX = 3.5\nPRINT A(X)\n"},
		{name: "subscript_store", want: "7 8", src: fill + "X = 2.5\nA(X) = 7\nX = 3.5\nA(X) = 8\nPRINT A(2); A(4)\n"},
		{name: "subscript_2d", want: "9", src: "DIM A(4, 4)\nX = 2.5\nY = 3.5\nA(X, Y) = 9\nPRINT A(2, 4)\n"},
		{name: "subscript_field", want: "9", src: "TYPE P\nX AS SINGLE\nEND TYPE\nDIM A(4) AS P\nX = 3.5\nA(X).X = 9\nPRINT A(4).X\n"},
		{name: "bound_single", want: "3 2 4", src: "N = 2.7\nDIM B(N)\nN = 2.5\nDIM C(N)\nN = 3.5\nREDIM D(N)\nPRINT UBOUND(B); UBOUND(C); UBOUND(D)\n"},
		{name: "bound_literal", want: "3 2 4", src: "DIM B(2.7), C(2.5), D(3.5)\nPRINT UBOUND(B); UBOUND(C); UBOUND(D)\n"},
		{name: "bound_lower", want: "2 4", src: "L = 1.6\nN = 3.5\nREDIM B(L TO N)\nPRINT LBOUND(B); UBOUND(B)\n"},
		{name: "bound_2d", want: "3 4", src: "N = 2.7\nM = 3.5\nREDIM B(N, M)\nPRINT UBOUND(B, 1); UBOUND(B, 2)\n"},
		{name: "tab", exact: true, want: "    x\n    x\n", src: "PRINT TAB(4.6); \"x\"\nN = 4.6\nPRINT TAB(N); \"x\"\n"},
		{name: "spc", exact: true, want: "   x\n   x\n  x\n", src: "PRINT SPC(2.6); \"x\"\nN = 2.6\nPRINT SPC(N); \"x\"\nN = 2.5\nPRINT SPC(N); \"x\"\n"},
		{name: "string_functions", want: "helllolloA 3 2 A", src: "X = 2.6\nPRINT LEFT$(\"hello\", X); RIGHT$(\"hello\", X); MID$(\"hello\", X, X); CHR$(64.6); LEN(SPACE$(X)); INSTR(1.6, \"aa\", \"a\"); HEX$(9.7)\n"},
		{name: "mid_statement", want: "aXYd aXYd", src: "A$ = \"abcd\"\nMID$(A$, 1.6, 2.5) = \"XYZ\"\nB$ = \"abcd\"\nS = 1.6\nL = 2.5\nMID$(B$, S, L) = \"XYZ\"\nPRINT A$; \" \"; B$\n"},
		{name: "file_numbers", want: "abcdefgh 0 -1", src: "F = 1.6\nOPEN \"t.txt\" FOR OUTPUT AS #F\nPRINT #F, \"abcdefgh\"\nCLOSE #F\nOPEN \"t.txt\" FOR INPUT AS #2\nLINE INPUT #1.6, A$\nPRINT A$; LOF(F) - LOF(2); EOF(1.6)\nCLOSE #1.6\n"},
		{name: "write_input", want: "5 6", src: "F = 1.6\nOPEN \"t.txt\" FOR OUTPUT AS #1.6\nWRITE #F, 5\nWRITE #1.6, 6\nCLOSE #2\nOPEN \"t.txt\" FOR INPUT AS #F\nINPUT #F, A\nINPUT #1.6, B\nPRINT A; B\n"},
		{name: "input_chars", want: "abc de", src: open + "OPEN \"t.txt\" FOR INPUT AS #2\nN = 2.6\nA$ = INPUT$(N, 1.6)\nPRINT A$; \" \"; INPUT$(1.6, #2)\n"},
		{name: "input_chars_keyboard", want: "abc", stdin: "abcdef\n", src: "PRINT INPUT$(2.6)\n"},
		{name: "seek", want: "b 4 c", src: open + "OPEN \"t.txt\" FOR BINARY AS #2\nP = 1.6\nSEEK #1.6, P\nGET$ 1.6, 1.4, A$\nP = 2.6\nPRINT A$; P + 1.4;\nSEEK 2, P\nGET$ 2, .6, B$\nPRINT B$\n"},
		{name: "record", vmSkip: vmNoFields, want: "xyz 9 9 2", src: "L = 2.6\nOPEN \"r.dat\" FOR RANDOM AS #1 LEN = L\nFIELD #1.4, L AS A$\nLSET A$ = \"xyz\"\nR = 2.6\nPUT #1.4, R\nLSET A$ = \"\"\nGET #.6, 2.6\nPRINT A$; LOF(1); LEN(A$) * 3; LOC(1) - 1\n"},
		{name: "fixed_length", want: "3 2 4", src: "CONST N = 2.6\nDIM A AS STRING * N, B AS STRING * 2.5, C(2) AS STRING * 3.5\nPRINT LEN(A); LEN(B); LEN(C(1))\n"},
		{name: "error", vmSkip: vmNoOnError, want: "7 6", src: "ON ERROR GOTO H\nERROR 6.6\nX = 6.5\nERROR X\nEND\nH:\nPRINT ERR;\nRESUME NEXT\n"},
		{name: "screen_statements", vmSkip: vmNoScreen, want: "\x1b[2J\x1b[H \x1b[3;5H \x1b[32m 5", src: "X = 2.6\nCLS .4\nPRINT\nLOCATE X, 4.6\nPRINT\nCOLOR 1.6\nPRINT 5\n"},
		{name: "screen_mode", vmSkip: vmNoScreen, want: "ok", src: "X = 11.6\nSCREEN X\nSCREEN 12.4\nPALETTE 1.4, X\nVIEW PRINT 1.4 TO 24.6\nCLS 1.6\nM = .6\nCLS M\nOPEN \"t.txt\" FOR OUTPUT AS #1\nSCREEN 0\nPRINT \"ok\"\n"},
	})
}

func TestBehaviourRoundLeftovers(t *testing.T) {
	const handler = "END\nH:\nPRINT \"err\"; ERR;\nN = N + 1\nIF N = 2 THEN RESUME NEXT\nRESUME\n"
	runBehaviour(t, []behaviourCase{
		{name: "negative_trapped", vmSkip: vmNoOnError, want: "err 5 err 5 err 5 err 5 err 5 err 5 abc", src: "ON ERROR GOTO H\nA$ = \"abc\"\nX = -1\nMID$(A$, 1, -1) = \"x\"\nMID$(A$, 1, X) = \"x\"\nLOCATE -1, 1\nLOCATE , X\nCOLOR X\nCLS -1\nPRINT A$\nEND\nH:\nPRINT \"err\"; ERR;\nRESUME NEXT\n"},
		{name: "read_same_item", vmSkip: vmNoOnError, want: "err 2 err 2 1 x 7", src: "ON ERROR GOTO H\nREAD A\nREAD B\nREAD C$, D\nPRINT A; C$; D\nDATA 1, x, 7\n" + handler},
		{name: "read_overflow_same_item", vmSkip: vmNoOnError, want: "err 6 err 6 40000", src: "ON ERROR GOTO H\nREAD A%\nREAD B\nPRINT B\nDATA 40000\n" + handler},
		{name: "read_bad_index_same_item", vmSkip: vmNoOnError, want: "err 9 err 9 x", src: "ON ERROR GOTO H\nDIM A$(3)\nI = 9\nREAD A$(I)\nREAD B$\nPRINT B$\nDATA x, y\n" + handler},
		{name: "read_list", want: "1 2 3 z 4.5", src: "DIM A(3)\nREAD I, A(I), J%, B$, D#\nPRINT I; A(1); J%; B$; D#\nDATA 1, 2, 3, z, 4.5\n"},
		// The index is evaluated before the item is read.
		{name: "read_in_index", want: "5 6", src: "DIM A(3)\nREAD A(F(0))\nREAD B\nPRINT A(2); B\nDATA 2, 5, 6\nFUNCTION F(X)\nREAD Y\nF = Y\nEND FUNCTION\n"},
		{name: "option_base_no_dim", want: "1 10 4", src: "OPTION BASE 1\nPRINT LBOUND(A); UBOUND(A)\nA(10) = 4\nPRINT A(10)\n"},
		{name: "option_base_no_dim_2d", want: "1 10 4", src: "OPTION BASE 1\nB(10, 1) = 4\nPRINT LBOUND(B, 2); UBOUND(B, 2); B(10, 1)\n"},
		{name: "option_base_no_dim_local", want: "1 10", src: "OPTION BASE 1\nCALL S\nSUB S\nA(1) = 2\nPRINT LBOUND(A); UBOUND(A)\nEND SUB\n"},
		{name: "erase_static_param", want: "0 3", src: "DIM A(3)\nA(1) = 5\nCALL S(A())\nPRINT A(1); UBOUND(A)\nSUB S(M())\nERASE M\nEND SUB\n"},
		{name: "redim_shared", want: "3 7 8", src: "REDIM SHARED A(3)\nA(2) = 7\nCALL S\nPRINT A(3)\nSUB S\nPRINT UBOUND(A); A(2)\nA(3) = 8\nEND SUB\n"},
		{name: "redim_shared_types", want: "5 hi 9 2", src: "TYPE P\nX AS INTEGER\nEND TYPE\nN = 4.6\nREDIM SHARED A(N) AS LONG, B$(2), C(1 TO 9) AS P\nB$(1) = \"hi\"\nC(9).X = 2\nCALL S\nSUB S\nPRINT UBOUND(A); B$(1); UBOUND(C); C(9).X\nEND SUB\n"},
		{name: "redim_shared_again", want: "3 20 6", src: "REDIM SHARED A(3)\nCALL S\nREDIM A(20)\nA(20) = 6\nCALL S\nPRINT A(20)\nSUB S\nPRINT UBOUND(A)\nEND SUB\n"},
	})
}

// The same faults without ON ERROR, which the VM does not know.
func TestRoundFatal(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
		line            int
	}{
		{"mid_length", "A$ = \"abc\"\nMID$(A$, 1, -1) = \"x\"\n", "Error 5: Illegal function call", 2},
		{"mid_length_variable", "A$ = \"abc\"\nX = -1\nMID$(A$, 1, X) = \"x\"\n", "Error 5: Illegal function call", 3},
		{"erase_dynamic_param", "REDIM A(3)\nCALL S(A())\nA(1) = 1\nSUB S(M())\nERASE M\nEND SUB\n", "Error 9: Subscript out of range", 3},
		{"subscript_rounds_out", "DIM A(3)\nX = 3.6\nA(X) = 1\n", "Error 9: Subscript out of range", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			src := tc.src + "PRINT \"finished\"\n"
			runFatal(t, src, tc.want, "finished")
			_, err := vmExec(t, src, "")
			want := fmt.Sprintf("vm runtime error: %s in line %d", tc.want, tc.line)
			if err == nil || !strings.HasSuffix(err.Error(), want) {
				t.Errorf("VM error %v, want %q", err, want)
			}
		})
	}
}
