package integration

import (
	"strings"
	"testing"
)

// RESUME and RETURN in a handler while subroutines are active.
func TestBehaviourErrCodesResume(t *testing.T) {
	const on = "ON ERROR GOTO H\n"
	// S retries at TRY, which is inside S, after an error in T.
	const retry = on + "GOSUB S\nPRINT \"back\"\nEND\nS:\nTRY:\nN = N + 1\n%CALL%\nPRINT \"done\"\nRETURN\nT:\nIF N < 2 THEN ERROR 5\nRETURN\nH:\nRESUME TRY\n"
	call := func(stmt string) string { return strings.Replace(retry, "%CALL%", stmt, 1) }
	const subP = "SUB P\nERROR 5\nPRINT \"wrong\"\nEND SUB\n"
	runBehaviour(t, skipOnError([]behaviourCase{
		{name: "resume_label_in_gosub", src: call("GOSUB T"), want: "done done back"},
		{name: "resume_label_in_on_gosub", src: call("ON 2 GOSUB H, T"), want: "done done back"},
		{name: "resume_label_in_gosub_call", src: call("IF N < 2 THEN CALL P") + subP, want: "done back"},
		{name: "resume_label_in_gosub_function", src: call("X = F(N)") + "FUNCTION F(N)\nF = 1 / (N - 1)\nEND FUNCTION\n", want: "done back"},
		{name: "resume_label_through_two_gosubs", src: call("GOSUB U") + "U:\nGOSUB T\nRETURN\n", want: "done done back"},
		{name: "resume_label_in_main_from_gosub_call", src: on + "GOSUB S\nPRINT \"wrong\"\nL:\nPRINT \"label\"\nEND\nS:\nCALL P\nRETURN\nH:\nRESUME L\n" + subP, want: "label"},
		{name: "resume_label_in_block", src: on + "GOSUB S\nPRINT \"back\"\nEND\nS:\nFOR I = 1 TO 3\nIF I = 2 THEN GOSUB T\nPRINT I\nNEXT\nL:\nPRINT \"label\"\nRETURN\nT:\nERROR 5\nRETURN\nH:\nRESUME L\n", want: "1 label 2 3 label back"},
		{name: "resume_next_in_called_sub", src: on + "ERROR 5\nPRINT \"after\"\nERROR 6\nPRINT \"end\"\nEND\nH:\nPRINT \"err\"; ERR\nGOSUB R\nPRINT \"wrong\"\nR:\nRESUME NEXT\n", want: "err 5 after err 6 end"},
		{name: "resume_retry_in_called_sub", src: on + "PRINT 6 / A\nEND\nH:\nGOSUB R\nPRINT \"wrong\"\nR:\nA = 2\nRESUME\n", want: "3"},
		{name: "resume_label_in_called_sub", src: on + "ERROR 5\nPRINT \"wrong\"\nL:\nPRINT \"label\"\nEND\nH:\nGOSUB R\nPRINT \"wrong\"\nR:\nRESUME L\n", want: "label"},
		{name: "resume_in_gosub_without_error", src: on + "GOSUB R\nPRINT \"back\"\nEND\nR:\nRESUME NEXT\nH:\nPRINT \"err\"; ERR\nEND\n", want: "err 20"},
		{name: "return_from_handler_through_sub", src: on + "GOSUB S\nPRINT \"back\"\nEND\nS:\nCALL P\nPRINT \"wrong\"\nRETURN\nH:\nRETURN\n" + subP, want: "back"},
		{name: "return_from_handler_nested_gosub", src: on + "GOSUB S\nPRINT \"back\"\nEND\nS:\nGOSUB T\nPRINT \"in s\"\nRETURN\nT:\nCALL P\nPRINT \"wrong\"\nRETURN\nH:\nRETURN\n" + subP, want: "in s back"},
	}))
}

func TestBehaviourErrCodesErl(t *testing.T) {
	const h = "END\nH:\nPRINT ERL\nRESUME NEXT\n"
	runBehaviour(t, skipOnError([]behaviourCase{
		{name: "erl_line", src: "ON ERROR GOTO H\n10 PRINT \"a\"\n20 ERROR 5\n" + h, want: "a 20"},
		{name: "erl_no_line", src: "ON ERROR GOTO H\nERROR 5\n" + h, want: "0"},
		{name: "erl_last_line_passed", src: "ON ERROR GOTO H\n10 PRINT \"a\"\nERROR 5\n" + h, want: "a 10"},
		{name: "erl_after_handler_with_lines", src: "10 ON ERROR GOTO 100\n20 ERROR 5\nERROR 6\n30 END\n100 PRINT ERL\n110 RESUME NEXT\n", want: "20 20"},
		{name: "erl_in_sub", src: "ON ERROR GOTO H\n10 CALL S\n" + h + "SUB S\n50 ERROR 5\nEND SUB\n", want: "50"},
	}))
}

func TestBehaviourErrCodesReturn(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"return_without_gosub", "RETURN\nPRINT \"finished\"\n"},
		{"return_from_handler_through_sub_without_gosub", "ON ERROR GOTO H\nCALL P\nPRINT \"finished\"\nEND\nH:\nRETURN\nSUB P\nERROR 5\nEND SUB\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// runFatal compares all of stderr, so there is no Go stack trace.
			runFatal(t, tc.src, "Error 3: RETURN without GOSUB", "finished")
		})
	}
}

// Each statement raises an error that the handler prints.
func TestBehaviourErrCodes(t *testing.T) {
	const file = "OPEN \"f.txt\" FOR OUTPUT AS #1\nPRINT #1, 1; 2\nCLOSE\n"
	var cases []behaviourCase
	for _, tc := range []struct{ name, stmts, want string }{
		{"return", "RETURN", "3"},
		{"power_zero", "PRINT 0 ^ -1", "11"},
		{"power_overflow", "A# = 10\nPRINT A# ^ 400", "6"},
		{"power_negative_base", "PRINT (-8) ^ .5", "5"},
		{"exp_overflow", "PRINT EXP(1000)", "6"},
		{"space", "A$ = SPACE$(-1)", "5"},
		{"string", "A$ = STRING$(-1, \"x\")", "5"},
		{"mid_start", "PRINT MID$(\"abc\", 0)", "5"},
		{"mid_length", "PRINT MID$(\"abc\", 1, -1)", "5"},
		{"left", "PRINT LEFT$(\"abc\", -1)", "5"},
		{"right", "PRINT RIGHT$(\"abc\", -1)", "5"},
		{"instr", "PRINT INSTR(0, \"abc\", \"b\")", "5"},
		{"on_goto", "ON -1 GOTO L\nL:", "5"},
		{"on_gosub", "ON 256 GOSUB L\nL:", "5"},
		{"error_0", "ERROR 0", "5"},
		{"error_300", "ERROR 300", "5"},
		{"screen", "SCREEN 77", "5"},
		{"locate", "LOCATE 99, 1", "5"},
		{"locate_column", "LOCATE 1, 0", "5"},
		{"print_using", "PRINT USING \"\"; 1", "5"},
		{"open_len", "OPEN \"r.dat\" FOR RANDOM AS #1 LEN = -1", "5"},
		{"field", "OPEN \"r.dat\" FOR RANDOM AS #1 LEN = 9\nFIELD #1, -1 AS A$", "5"},
		{"get_count", "OPEN \"r.dat\" FOR BINARY AS #1\nGET$ 1, -1, A$", "5"},
		{"view_print", "VIEW PRINT 20 TO 10", "5"},
		{"view_print_row", "VIEW PRINT 0 TO 10", "5"},
		{"file_0", "OPEN \"f.txt\" FOR OUTPUT AS #0", "52"},
		{"file_300", "OPEN \"f.txt\" FOR OUTPUT AS #300", "52"},
		{"output_twice", "OPEN \"f.txt\" FOR OUTPUT AS #1\nOPEN \"f.txt\" FOR OUTPUT AS #2", "55"},
		{"eof_output", "OPEN \"f.txt\" FOR OUTPUT AS #1\nPRINT EOF(1)", "54"},
		{"open_folder_input", "MKDIR \"d\"\nOPEN \"d\" FOR INPUT AS #1", "75"},
		{"open_folder_output", "MKDIR \"d\"\nOPEN \"d\" FOR OUTPUT AS #1", "75"},
		{"open_empty", "OPEN \"\" FOR INPUT AS #1", "64"},
		{"read_text", "READ A\nDATA abc", "2"},
		{"inputf_end", file + "OPEN \"f.txt\" FOR INPUT AS #1\nINPUT #1, A, B, C", "62"},
	} {
		src := "ON ERROR GOTO H\n" + tc.stmts + "\nPRINT \"not trapped\"\nEND\nH:\nPRINT \"err\"; ERR\nEND\n"
		cases = append(cases, behaviourCase{name: tc.name, src: src, want: "err " + tc.want})
	}
	const in = "CLOSE\nOPEN \"f.txt\" FOR INPUT AS #1\n"
	const out = "OPEN \"f.txt\" FOR OUTPUT AS #1\n"
	cases = append(cases,
		behaviourCase{name: "inputf_blank_separated", src: file + in + "INPUT #1, A, B\nPRINT A; B; EOF(1)\n", want: "1 2 -1"},
		behaviourCase{name: "inputf_mixed", src: out + "PRINT #1, \"3 , 4,\"; CHR$(34); \"a b\"; CHR$(34)\nPRINT #1,\nPRINT #1, 5; \"x y\"\n" + in + "INPUT #1, A, B, C$, D, D$\nPRINT A; B; C$; D; D$; EOF(1)\n", want: "3 4 a b 5 x y-1"},
		behaviourCase{name: "input_twice", src: file + "OPEN \"f.txt\" FOR INPUT AS #1\nOPEN \"f.txt\" FOR INPUT AS #2\nINPUT #2, A\nPRINT A\n", want: "1"},
		behaviourCase{name: "inputf_blank_before_quote", src: out + "PRINT #1, \" 1 , \"; CHR$(34); \"a,b\"; CHR$(34); \"  , c\"\n" + in + "INPUT #1, N, A$, B$\nPRINT N; \"[\"; A$; \"][\"; B$; \"]\"; EOF(1)\n", want: "1 [a,b][c]-1"},
		behaviourCase{name: "inputf_empty_lines", src: out + "PRINT #1, \"\"\nPRINT #1, 7\nPRINT #1, \"\"\nPRINT #1, \"x\"\nWRITE #1, \"\"\nPRINT #1, \"1,,2\"\n" + in + "INPUT #1, N, A$, B$, C, D, E\nPRINT N; A$; \"[\"; B$; \"]\"; C; D; E; EOF(1)\n", want: "7 x[] 1 0 2 -1"},
		// Arguments at the limit stay valid.
		behaviourCase{name: "limits", src: "PRINT SPACE$(0); LEFT$(\"abc\", 0); MID$(\"abc\", 2); MID$(\"abc\", 3, 0); MID$(\"abc\", 9); INSTR(1, \"abc\", \"b\"); 0 ^ 0; (-2) ^ 3\nON 0 GOTO L\nPRINT \"next\"\nL:\nREAD A, B\nDATA , -1.5D1\nPRINT A; B\n", want: "bc 2 1 -8 next 0 -15"},
	)
	runBehaviour(t, skipOnError(cases))
}

// skipOnError marks the rows that use ON ERROR, which the VM does not support.
func skipOnError(cases []behaviourCase) []behaviourCase {
	for i := range cases {
		if strings.Contains(cases[i].src, "ON ERROR") {
			cases[i].vmSkip = vmNoOnError
		}
	}
	return cases
}
