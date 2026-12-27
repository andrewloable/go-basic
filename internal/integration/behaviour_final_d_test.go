package integration

import "testing"

// The final review: a FUNCTION without parameters that calls itself by its name,
// EOF after GET, LOC of a sequential file, CIRCLE with an aspect, COLOR in SCREEN 1.
func TestBehaviourFinalD(t *testing.T) {
	const abc = "OPEN \"t.bin\" FOR OUTPUT AS #1\nPRINT #1, \"abc\";\nCLOSE\nOPEN \"t.bin\" FOR BINARY AS #1\n"
	const records = "OPEN \"r.dat\" FOR RANDOM AS #1 LEN = 2\nFOR I% = 1 TO 3\nPUT #1, , I%\nNEXT\nCLOSE\nOPEN \"r.dat\" FOR RANDOM AS #1 LEN = 2\n"
	runBehaviour(t, []behaviourCase{
		{name: "self_call_without_parameters", want: "102", src: "DIM SHARED N\nN = 3\nPRINT F\nFUNCTION F\nN = N - 1\nIF N = 0 THEN F = 100 ELSE F = F + 1\nEND FUNCTION\n"},
		{name: "self_call_other_suffix", want: "102", src: "DIM SHARED N\nN = 3\nPRINT F%\nFUNCTION F%\nN = N - 1\nIF N = 0 THEN\nF = 100\nELSE\nF = F + 1\nEND IF\nEND FUNCTION\n"},
		{name: "self_call_string", want: "xaa", src: "DIM SHARED N\nPRINT F$\nFUNCTION F$\nN = N + 1\nIF N = 3 THEN\nF$ = \"x\"\nELSE\nF$ = F$ + \"a\"\nEND IF\nEND FUNCTION\n"},
		{name: "self_call_static", want: "102 3", src: "PRINT F; C\nFUNCTION F STATIC\nN = N + 1\nIF N = 3 THEN F = 100 ELSE F = F + 1\nEND FUNCTION\nFUNCTION C STATIC\nK = K + 1\nIF K < 3 THEN C = C ELSE C = K\nEND FUNCTION\n"},
		{name: "self_call_argument", want: "1 5 5", src: "DIM SHARED N\nPRINT F\nFUNCTION F\nN = N + 1\nIF N = 3 THEN\nF = 1\nELSE\nCALL SHOW(F)\nF = 5\nEND IF\nEND FUNCTION\nSUB SHOW (X)\nPRINT X;\nX = X * 2\nEND SUB\n"},
		{name: "result_stays_a_target", want: "12 5 bXa 8 4", stdin: "8\n", src: "PRINT I%; S; M$; R; L\nFUNCTION I%\nI% = 2\nINCR I%, 11\nDECR I%\nEND FUNCTION\nFUNCTION S\nX = 5\nSWAP S, X\nEND FUNCTION\n" +
			"FUNCTION M$\nM$ = \"bba\"\nMID$(M$, 2, 1) = \"X\"\nEND FUNCTION\nFUNCTION R\nREAD R\nEND FUNCTION\nFUNCTION L\nFOR L = 1 TO 3\nNEXT\nEND FUNCTION\nDATA 8\n"},
		{name: "parameters_keep_the_variable", want: "6", src: "PRINT S(3)\nFUNCTION S (N)\nFOR I = 1 TO N\nS = S + I\nNEXT\nEND FUNCTION\n"},
		{name: "def_fn_keeps_the_variable", want: "3", src: "DEF FNA\nFNA = 1\nFNA = FNA + 2\nEND DEF\nPRINT FNA\n"},

		{name: "eof_binary", vmSkip: vmNoFields, want: "abc.", src: abc + "DIM C AS STRING * 1\nDO\nGET #1, , C\nIF EOF(1) THEN EXIT DO\nPRINT C;\nLOOP\nPRINT \".\"\n"},
		{name: "eof_random", vmSkip: vmNoFields, want: "1 2 3 .", src: records + "DO\nGET #1, , X%\nIF EOF(1) THEN EXIT DO\nPRINT X%;\nLOOP\nPRINT \".\"\n"},
		{name: "eof_random_field", vmSkip: vmNoFields, want: "1 2 3 .", src: records + "FIELD #1, 2 AS A$\nDO\nGET #1\nIF EOF(1) THEN EXIT DO\nPRINT CVI(A$);\nLOOP\nPRINT \".\"\n"},
		{name: "eof_loop_reads_once_more", vmSkip: vmNoFields, want: "1 2 3 0", src: records + "DO WHILE NOT EOF(1)\nGET #1, , X%\nPRINT X%;\nLOOP\n"},
		{name: "eof_get_string", want: "abc.-1 0 0", src: abc + "DO\nGET$ 1, 1, C$\nIF EOF(1) THEN EXIT DO\nPRINT C$;\nLOOP\nPRINT \".\"; EOF(1);\nSEEK #1, 3\nPRINT EOF(1);\nGET$ 1, 1, C$\nPRINT EOF(1)\n"},

		{name: "loc_sequential", want: "0 1 1 2 0 1 2 258", src: "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT LOC(1);\nPRINT #1, \"a\";\nPRINT LOC(1);\nPRINT #1, STRING$(127, \"b\");\nPRINT LOC(1);\nPRINT #1, STRING$(128, \"c\")\nCLOSE\n" +
			"OPEN \"t.txt\" FOR INPUT AS #1\nA$ = INPUT$(0, #1)\nL = LOF(1)\nPRINT 2; LOC(1);\nA$ = INPUT$(128, #1)\nPRINT LOC(1);\nA$ = INPUT$(1, #1)\nPRINT LOC(1); L\n"},

		{name: "paint_in_ellipse", vmSkip: vmNoGraphics, want: "0", src: "SCREEN 12\nCIRCLE (320,240), 50, 5, , , .5\nPAINT (320,230), 3, 5\nA = POINT(10,10)\nSCREEN 0\nPRINT A\n"},
		{name: "color_in_screen_1", vmSkip: vmNoGraphics, exact: true, want: " 3  3 \n", src: "SCREEN 1\nCOLOR 0, 1\nPSET (5,5)\nCOLOR 2\nPSET (6,5)\nA = POINT(5,5)\nB = POINT(6,5)\nSCREEN 0\nPRINT A; B\n"},
		{name: "screen_resets_text_color", vmSkip: vmNoGraphics, exact: true, want: "\x1b[96m\x1b[0m 1 \n", src: "SCREEN 12\nCOLOR 11\nSCREEN 0\nSCREEN 0\nPRINT 1\n"},
	})
}
