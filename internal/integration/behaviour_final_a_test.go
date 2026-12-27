package integration

import (
	"strings"
	"testing"
)

func TestBehaviourFinalA(t *testing.T) {
	// H prints the error and continues, so that each fault of a program is seen.
	const on = "ON ERROR GOTO H\n"
	const handler = "END\nH:\nPRINT \"err\"; ERR;\nRESUME NEXT\n"
	trapped := func(name, want, src string) behaviourCase {
		return behaviourCase{name: name, vmSkip: vmNoOnError, want: want, src: on + src + handler}
	}
	file := func(items, read string) string {
		return "OPEN \"f\" FOR OUTPUT AS #1\nPRINT #1, " + items + "\nCLOSE\nOPEN \"f\" FOR INPUT AS #1\n" + read
	}
	runBehaviour(t, []behaviourCase{
		// LINE INPUT # into a number: PRINT # writes blanks around it.
		{name: "line_input_number", want: "7", src: file("7", "LINE INPUT #1, L%\nPRINT L%\n")},
		{name: "line_input_types", want: "-7 2.5 1E+20", src: file("-7: PRINT #1, 2.5: PRINT #1, \"1D+20\"", "LINE INPUT #1, L&\nLINE INPUT #1, X\nLINE INPUT #1, D\nPRINT L&; X; D\n")},
		trapped("line_input_overflow", "err 6 0", file("40000", "LINE INPUT #1, A%\nPRINT A%\n")),

		// Floating-point overflow. The variable keeps its value.
		trapped("single_mul", "err 6 5", "X = 1E30\nY = 5\nY = X * X\nPRINT Y\n"),
		trapped("single_add", "err 6 err 6 5", "X = 3E38\nY = 5\nY = X + X\nY = -X - X\nPRINT Y\n"),
		trapped("single_div", "err 6 5", "X = 3E38\nY = 5\nY = X / 1E-30\nPRINT Y\n"),
		trapped("single_from_double", "err 6 5", "X# = 1D300\nY = 5\nY = X#\nPRINT Y\n"),
		trapped("double_mul", "err 6 5", "X# = 1D300\nY# = 5\nY# = X# * X#\nPRINT Y#\n"),
		trapped("incr_decr", "err 6 err 6 err 6 3E+38 -1D+308 4", "X = 3E38\nINCR X, X\nX# = -1D308\nDECR X#, 1D308\nY = 4\nINCR Y, -X#\nPRINT X; X#; Y\n"),
		trapped("read", "err 6 5", "Y = 5\nREAD Y\nPRINT Y\nDATA 1D300\n"),
		trapped("input_file", "err 6 5 1D+300", file("\"1D300\": PRINT #1, \"1D300\"", "Y = 5\nINPUT #1, Y\nINPUT #1, Y#\nPRINT Y; Y#\n")),
		{name: "input_keyboard", vmSkip: vmNoOnError, stdin: "1D300\n", want: "? err 6 5", src: on + "Y = 5\nINPUT Y\nPRINT Y\n" + handler},
		trapped("element_field", "err 6 err 6 1 2", "TYPE T\nF AS SINGLE\nEND TYPE\nDIM R AS T, A(3)\nX = 1E30\nA(1) = 1\nR.F = 2\nA(1) = X * X\nR.F = X * X\nPRINT A(1); R.F\n"),
		// RESUME NEXT continues in the function, whose result is still 0.
		trapped("function_result", "err 6 0", "Y = 5\nY = F(1E30)\nPRINT Y\nFUNCTION F(X)\nF = X * X\nEND FUNCTION\n"),
		trapped("argument", "err 6 err 6 1", "X# = 1D300\nCALL S(X#)\nCALL S(X# * X#)\nCALL S(1)\nSUB S(X)\nX = X + 0\nPRINT X\nEND SUB\n"),
		trapped("def_fn", "err 6 5", "DEF FNA(X) = X * X\nY = 5\nY = FNA(1E30)\nPRINT Y\n"),
		trapped("printed", "err 6 err 6 err 6 err 6 ok", "X = 1E30\nX# = 1D300\nPRINT X * X\nPRINT X# * X#\nPRINT USING \"##\"; X * X\nA$ = STR$(X * X)\nPRINT \"ok\"\n"),
		trapped("printed_constant", "err 6 ok", "PRINT 1E30 * 1E30\nPRINT \"ok\"\n"),
		trapped("csng_mks", "err 6 err 6 5", "X# = 1D300\nY = 5\nY# = CSNG(X#)\nA$ = MKS$(X#)\nPRINT Y\n"),
		trapped("for_header", "err 6 ok", "X# = 1D300\nFOR I = 1 TO X#\nPRINT I\nNEXT\nPRINT \"ok\"\n"),

		// Large values that fit.
		{name: "no_overflow", want: "2E+38 3E+38 1.5E+38 3.5 2D+300 3E+38", src: "X = 1E38\nY = X * 2\nZ = 3E38\nA% = 7\nW = A% / 2\nD# = 1D300\nD# = D# * 2\nPRINT Y; Z + 1; Z / 2; W; D#; Z + A%\n"},
		// As with an INTEGER counter, the loop ends before the counter overflows.
		{name: "for_ends", want: "1D+308 1D+308", src: "L# = 1.5D308\nFOR X# = 1D308 TO L# STEP 1D308\nPRINT X#\nNEXT\nPRINT X#\n"},
		{name: "for_ends_single", vmSkip: vmNoSingle, want: "3E+38 3E+38", src: "L = 3.4E38\nFOR X = 3E38 TO L STEP 3E38\nPRINT X\nNEXT\nPRINT X\n"},

		// PUT$ and GET$ with #.
		{name: "put_get_hash", want: "abc de", src: "OPEN \"f\" FOR BINARY AS #1\nPUT$ #1, \"abc\"\nPUT$ 1, \"de\"\nCLOSE\nOPEN \"f\" FOR BINARY AS #1\nGET$ #1, 3, A$\nGET$ 1, 2, B$\nPRINT A$; \" \"; B$\n"},
	})
}

// Without ON ERROR the overflow ends the program, also in the VM for DOUBLE.
func TestFloatOverflowFatal(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"store", "X# = 1D300\nY# = X# * X#\nPRINT \"no\"\n"},
		{"print", "X# = 1D300\nPRINT X# * X#\nPRINT \"no\"\n"},
		{"print_using", "X# = 1D300\nPRINT USING \"##\"; X# * X#\nPRINT \"no\"\n"},
		{"incr", "X# = 1D308\nINCR X#, X#\nPRINT \"no\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			const want = "Error 6: Overflow"
			stdout, stderr, code := execBasic(t, buildBasic(t, tc.src), "")
			if code == 0 || stdout != "" || !strings.Contains(stderr, want) {
				t.Errorf("exit code %d, stdout %q, stderr %q; want %q", code, stdout, stderr, want)
			}
			out, err := vmExec(t, tc.src, "")
			if err == nil || out != "" || !strings.Contains(strings.ToLower(err.Error()), "overflow") {
				t.Errorf("VM: output %q, error %v; want an overflow", out, err)
			}
		})
	}
}
