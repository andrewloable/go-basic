package integration

import (
	"strings"
	"testing"
)

// The child of SHELL writes to the stdout of the process, but the test helper of
// the VM collects the text of PRINT and writes it at the end.
const vmShellOrder = "the test helper writes the text of PRINT after that of the command"

func TestBehaviourUnsupported(t *testing.T) {
	const on = "ON ERROR GOTO H\n"
	const h = "END\nH:\nPRINT \"error\"; ERR\nRESUME NEXT\n"
	runBehaviour(t, []behaviourCase{
		{name: "shell", src: "SHELL \"echo hi\"\n", want: "hi"},
		{name: "shell_expr", src: "C$ = \"echo\"\nSHELL C$ + \" hi\": SHELL \"echo there\" ' comment\n", want: "hi there"},
		{name: "shell_in_sub", src: "CALL S(\"hi\")\nSUB S (T$)\nIF T$ = \"hi\" THEN SHELL \"echo \" + T$ ELSE PRINT \"no\"\nEND SUB\n", want: "hi"},
		{name: "shell_order", vmSkip: vmShellOrder, src: "PRINT \"a\"\nSHELL \"echo b\"\nPRINT \"c\"\n", want: "a b c"},
		{name: "shell_exit_code", src: "SHELL \"exit 3\"\nPRINT \"next\"\n", want: "next"},
		{name: "shell_trapping", vmSkip: vmNoOnError, src: on + "SHELL \"exit 3\"\nSHELL \"echo b\"\nERROR 5\n" + h, want: "b error 5"},

		// The program defines the name of an unsupported function itself.
		{name: "own_array_inp", src: "DIM INP(5)\nFOR I = 1 TO 5\nINP(I) = I * 2\nNEXT I\nPRINT INP(2) + INP(5); UBOUND(INP)\n", want: "14 5"},
		{name: "own_function_dir", src: "PRINT DIR$(\"x\")\nFUNCTION DIR$ (P$)\nDIR$ = P$ + \"!\"\nEND FUNCTION\n", want: "x!"},
		{name: "own_function_instat", src: "PRINT INSTAT + 1\nFUNCTION INSTAT\nINSTAT = 4\nEND FUNCTION\n", want: "5"},
		{name: "own_array_screen", src: "DIM SCREEN(3)\nSCREEN(1) = 7\nPRINT SCREEN(1)\n", want: "7"},
		{name: "own_array_varptr_str", src: "DIM VARPTR$(3)\nVARPTR$(1) = \"v\"\nPRINT VARPTR$(1)\n", want: "v"},
		{name: "own_parameter", src: "N = 3\nCALL S(N)\nPRINT N\nSUB S (INP)\nINP = INP + 1\nEND SUB\n", want: "4"},
		{name: "own_variable", src: "ENDMEM = 5\nCALL S\nPRINT ENDMEM\nSUB S\nSHARED ENDMEM\nENDMEM = ENDMEM + 1\nEND SUB\n", want: "6"},
		{name: "own_variable_deffn", src: "ENDMEM = 5\nDEF FNA(X) = X + ENDMEM\nPRINT FNA(1)\n", want: "6"},
		{name: "plain_variable_dir", src: "DIR$ = \"C:\"\nPRINT DIR$\n", want: "C:"},

		{name: "exit_select", src: "FOR I = 1 TO 3\nSELECT CASE I\nCASE 2\nIF I = 2 THEN EXIT SELECT\nPRINT \"no\"\nCASE ELSE\nPRINT I\nEND SELECT\nPRINT \"n\"\nNEXT I\n", want: "1 n n 3 n"},
		{name: "exit_select_nested", src: "SELECT CASE 1\nCASE 1\nSELECT CASE 2\nCASE ELSE\nEXIT SELECT\nEND SELECT\nPRINT \"outer\"\nEXIT SELECT\nPRINT \"no\"\nEND SELECT\nPRINT \"end\"\n", want: "outer end"},
		{name: "exit_if", src: "A = 1\nIF A = 1 THEN\nPRINT \"in\"\nIF A = 1 THEN EXIT IF\nPRINT \"no\"\nELSE\nPRINT \"else\"\nEND IF\nPRINT \"end\"\n", want: "in end"},
		{name: "exit_if_through_loop", src: "IF 1 THEN\nFOR I = 1 TO 3\nPRINT I\nEXIT IF\nNEXT I\nPRINT \"no\"\nELSEIF 2 THEN\nPRINT \"no\"\nEND IF\nPRINT \"end\"\n", want: "1 end"},
		{name: "exit_loop_through_if", src: "DO\nIF 1 THEN\nSELECT CASE 1\nCASE 1\nN = N + 1\nIF N = 2 THEN EXIT LOOP\nEXIT IF\nEND SELECT\nPRINT \"no\"\nEND IF\nPRINT N\nLOOP\nPRINT \"end\"; N\n", want: "1 end 2"},
		{name: "exit_if_flow_continues", src: "PRINT F(1); F(2)\nFUNCTION F (N)\nGOSUB G\nF = 9\nEXIT FUNCTION\nG:\nIF N = 1 THEN\nIF N = 1 THEN EXIT IF\nEXIT FUNCTION\nELSE\nEXIT FUNCTION\nEND IF\nRETURN\nEND FUNCTION\n", want: "9 0"},
		{name: "exit_blocks_trapping", vmSkip: vmNoOnError, src: on + "IF ABS(1) = 1 THEN\nSELECT CASE ABS(2)\nCASE 2\nIF ABS(1) = 1 THEN EXIT SELECT\nPRINT \"no\"\nEND SELECT\nPRINT \"a\"\nIF ABS(1) = 1 THEN EXIT IF\nPRINT \"no\"\nEND IF\nERROR 5\nPRINT \"end\"\n" + h, want: "a error 5 end"},
	})
}

// Both backends must refuse these programs with the line and column.
func TestUnsupportedErrors(t *testing.T) {
	const loop = "outside of a loop (DO or WHILE)"
	for _, tc := range []struct{ name, src, want string }{
		{"shell_interactive", "PRINT 1\nSHELL\n", "2:1: SHELL without a command is not supported"},

		{"dir", "PRINT 1\nPRINT DIR$(\"*.bas\")\n", "2:7: DIR$ is not supported"},
		{"instat", "IF INSTAT THEN PRINT 1\n", "1:4: INSTAT is not supported"},
		{"screen", "\nPRINT SCREEN(1, 1)\n", "2:7: the function SCREEN is not supported"},
		{"varptr", "A = VARPTR(B)\n", "1:5: VARPTR is not supported"},
		{"varseg", "A = VARSEG(B)\n", "1:5: VARSEG is not supported"},
		{"varptr_str", "A$ = VARPTR$(B)\n", "1:6: VARPTR$ is not supported"},
		{"inp", "A = 1 + inp(96)\n", "1:9: INP is not supported"},
		{"endmem", "PRINT ENDMEM\n", "1:7: ENDMEM is not supported"},
		{"erdev", "PRINT ERDEV\n", "1:7: ERDEV is not supported"},
		{"erdev_str", "PRINT ERDEV$\n", "1:7: ERDEV$ is not supported"},
		{"ioctl_str", "A$ = IOCTL$(1)\n", "1:6: IOCTL$ is not supported"},

		{"exit_loop", "PRINT 1\nEXIT LOOP\n", "2:1: EXIT LOOP " + loop},
		{"exit_loop_in_for", "FOR I = 1 TO 2\nEXIT LOOP\nNEXT I\n", "2:1: EXIT LOOP " + loop},
		{"exit_do", "WHILE 1\nEXIT DO\nWEND\n", "2:1: EXIT DO outside of a DO loop"},
		{"exit_for", "DO\nEXIT FOR\nLOOP\n", "2:1: EXIT FOR outside of a FOR loop"},
		{"exit_for_after", "FOR I = 1 TO 2\nNEXT I\nEXIT FOR\n", "3:1: EXIT FOR outside of a FOR loop"},
		{"exit_while", "IF A THEN EXIT WHILE\n", "1:11: EXIT WHILE outside of a WHILE loop"},
		{"exit_sub", "EXIT SUB\n", "1:1: EXIT SUB outside of a SUB"},
		{"exit_sub_in_function", "FUNCTION F\nEXIT SUB\nEND FUNCTION\n", "2:1: EXIT SUB outside of a SUB"},
		{"exit_function", "SUB S\nEXIT FUNCTION\nEND SUB\n", "2:1: EXIT FUNCTION outside of a FUNCTION"},
		{"exit_def", "EXIT DEF\n", "1:1: EXIT DEF outside of a DEF FN"},
		{"exit_select", "EXIT SELECT\n", "1:1: EXIT SELECT outside of a SELECT CASE block"},
		{"exit_if", "IF A THEN EXIT IF\n", "1:11: EXIT IF outside of an IF block"},
		{"exit_nothing", "DO\nEXIT\nLOOP\n", "2:1: expected FOR, DO, WHILE, LOOP, SELECT, IF, SUB, FUNCTION or DEF after EXIT"},

		{"include_comment", "PRINT 1\n'$INCLUDE: 'a.bi'\n", "2:1: $INCLUDE is not supported"},
		{"include_rem", "REM $INCLUDE: 'a.bi'\n", "1:1: $INCLUDE is not supported"},

		{"on_timer", "PRINT 1\nON TIMER(5) GOSUB H\nEND\nH:\nRETURN\n", "2:1: ON TIMER is not supported"},
		{"on_key", "ON KEY(1) GOSUB H\nEND\nH:\nRETURN\n", "1:1: ON KEY is not supported"},
		{"on_com", "ON COM(1) GOSUB H\nEND\nH:\nRETURN\n", "1:1: ON COM is not supported"},
		{"on_pen", "ON PEN GOSUB H\nEND\nH:\nRETURN\n", "1:1: ON PEN is not supported"},
		{"on_play", "ON PLAY(3) GOSUB H\nEND\nH:\nRETURN\n", "1:1: ON PLAY is not supported"},
		{"on_strig", "ON STRIG(0) GOSUB H\nEND\nH:\nRETURN\n", "1:1: ON STRIG is not supported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, parseErrs, semErrs, _ := transpile(tc.src)
			if errs := append(parseErrs, semErrs...); len(errs) != 1 || errs[0] != tc.want {
				t.Errorf("transpile: got %q, want %q", errs, tc.want)
			}
			if _, err := vmRun(tc.src, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("VM: got %v, want %q", err, tc.want)
			}
		})
	}
}
