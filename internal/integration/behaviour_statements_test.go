package integration

import "testing"

func TestBehaviourStatements(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "delay_waits_and_mid", src: "T = TIMER\nDELAY 0.3\nIF TIMER - T < 0.2 THEN PRINT \"no delay\"\nA$ = \"hello\"\nMID$(A$, 1, 1) = \"J\"\nPRINT A$\n", want: "Jello"},
		{name: "mid_no_length", src: "A$ = \"abcdef\"\nMID$(A$, 3) = \"XYZW123\"\nPRINT A$\n", want: "abXYZW"},
		{name: "mid_array", src: "DIM B$(3)\nB$(2) = \"xyz\"\nI = 2\nMID$(B$(I), I, 1) = \"-\"\nPRINT B$(2)\n", want: "x-z"},
		{name: "mid_in_procedures", src: "A$ = \"abc\"\nCALL S(A$)\nPRINT A$\nPRINT F$(\"xyz\")\nSUB S (P$)\nMID$(P$, 2, 1) = \"-\"\nEND SUB\nFUNCTION F$ (Q$)\nF$ = Q$\nMID$(F$, 1) = \"+\"\nEND FUNCTION\n", want: "a-c +yz"},
		{name: "sleep_secs", src: "T = TIMER\nSLEEP 1\nIF TIMER - T > 0.9 THEN PRINT \"ok\"\n", want: "ok"},
		{name: "sleep_no_terminal", src: "SLEEP\nSLEEP 0\nN = 0\nSLEEP N\nSLEEP: PRINT \"ok\"\n", want: "ok"},
		{name: "sleep_as_name", src: "SLEEP = 3\nPRINT SLEEP\n", want: "3"},
		{name: "color_keeps_bg", vmSkip: vmNoScreen, exact: true, src: "COLOR 7, 1\nCOLOR 14\nCOLOR , 4\n", want: "\x1b[37;44m\x1b[93m\x1b[41m"},
		{name: "locate_keeps_rest", vmSkip: vmNoScreen, exact: true, src: "LOCATE 2, 3\nLOCATE , 5\nLOCATE 7\nLOCATE\nLOCATE , , 0\n", want: "\x1b[2;3H\x1b[5G\x1b[7d"},
	})
}
