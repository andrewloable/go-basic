package integration

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Faults of expressions, array accesses and READ are BASIC errors.
func TestBehaviourErrorsFatal(t *testing.T) {
	const (
		data      = "Error 4: Out of DATA"
		call      = "Error 5: Illegal function call"
		overflow  = "Error 6: Overflow"
		subscript = "Error 9: Subscript out of range"
		zero      = "Error 11: Division by zero"
	)
	for _, tc := range []struct{ name, src, wantErr string }{
		{"fault_read", "READ A\nREAD B\nDATA 1\n", data},
		{"fault_read_string", "READ A$\n", data},
		{"fault_read_array", "DIM A(2)\nFOR I = 0 TO 2\nREAD A(I)\nNEXT\nDATA 1, 2\n", data},
		{"fault_div", "A = 0\nPRINT 5 / A\n", zero},
		{"fault_div_literal", "PRINT 5 / 0\n", zero},
		{"fault_int_div", "A% = 0\nPRINT 5 \\ A%\n", zero},
		{"fault_int_div_literal", "PRINT 5 \\ 0\n", zero},
		{"fault_mod", "A = 0\nPRINT 5 MOD A\n", zero},
		{"fault_mod_literal", "PRINT 5 MOD (1 - 1)\n", zero},
		{"fault_subscript", "DIM A(3)\nI = 10\nA(I) = 5\n", subscript},
		{"fault_subscript_negative", "DIM A(3, 3)\nI = -1\nPRINT A(1, I)\n", subscript},
		{"fault_subscript_in_sub", "CALL S\nSUB S\nDIM A(3)\nI = 4\nPRINT A(I)\nEND SUB\n", subscript},
		{"fault_dim_negative", "N = -5\nDIM A(N)\n", subscript},
		{"fault_erased", "REDIM A(3)\nERASE A\nA(1) = 1\n", subscript},
		{"fault_sqr", "X = -1\nPRINT SQR(X)\n", call},
		{"fault_log", "X = 0\nPRINT LOG(X)\n", call},
		{"fault_chr", "X = 300\nPRINT CHR$(X)\n", call},
		{"fault_asc", "PRINT ASC(A$)\n", call},
		{"fault_cvi", "PRINT CVI(\"a\")\n", call},
		{"fault_cint", "X = 40000\nPRINT CINT(X)\n", overflow},
		{"error_in_handler", "ON ERROR GOTO H\nERROR 5\nEND\nH:\nA = 0\nPRINT 1 / A\nRESUME NEXT\n", zero},
		{"error_in_sub_of_handler", "ON ERROR GOTO H\nERROR 5\nEND\nH:\nCALL S\nRESUME NEXT\nSUB S\nERROR 7\nEND SUB\n", "Error 7: Out of memory"},
		{"error_in_handler_from_sub", "ON ERROR GOTO H\nCALL S\nEND\nH:\nERROR 7\nRESUME NEXT\nSUB S\nERROR 5\nEND SUB\n", "Error 7: Out of memory"},
		{"error_after_goto_out_of_handler", "ON ERROR GOTO H\nERROR 5\nEND\nH:\nGOTO M\nM:\nERROR 7\n", "Error 7: Out of memory"},
		{"on_error_goto_0", "ON ERROR GOTO H\nON ERROR GOTO 0\nERROR 5\nEND\nH:\nRESUME NEXT\n", call},
		{"on_error_goto_0_in_handler", "ON ERROR GOTO H\nERROR 5\nEND\nH:\nON ERROR GOTO 0\nRESUME NEXT\n", call},
		{"on_error_goto_0_in_sub", "ON ERROR GOTO H\nCALL S\nEND\nH:\nRESUME NEXT\nSUB S\nON ERROR GOTO 0\nERROR 5\nEND SUB\n", call},
		{"resume_without_error", "RESUME NEXT\n", "Error 20: RESUME without error"},
		{"return_of_handler_without_gosub", "ON ERROR GOTO H\nERROR 5\nEND\nH:\nRETURN\n", "Error 3: RETURN without GOSUB"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// runFatal compares all of stderr, so there is no Go stack trace.
			runFatal(t, tc.src+"PRINT \"finished\"\n", tc.wantErr, "finished")
		})
	}
}

// GOBASIC_DEBUG=1 shows where a Go fault happened.
func TestBehaviourErrorsDebug(t *testing.T) {
	t.Parallel()
	bin := buildBasic(t, "DIM A(3)\nI = 10\nA(I) = 5\n")
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS=1", "GOBASIC_DEBUG=1")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "goroutine") {
		t.Errorf("err %v, output %q; want a Go stack trace", err, out)
	}
}

// ON ERROR GOTO, RESUME, RESUME NEXT and RESUME label.
func TestBehaviourErrorsResume(t *testing.T) {
	const next = "END\nH:\nPRINT \"err\"; ERR\nRESUME NEXT\n"
	const on = "ON ERROR GOTO H\n"
	runBehaviour(t, skipVM(vmNoOnError, []behaviourCase{
		{name: "resume_next", src: on + "ERROR 5\nPRINT \"after\"\n" + next, want: "err 5 after"},
		{name: "resume_retry", src: on + "OPEN \"f.txt\" FOR INPUT AS #1\nINPUT #1, A$\nPRINT A$\nEND\nH:\nPRINT \"err\"; ERR\nOPEN \"f.txt\" FOR OUTPUT AS #2\nPRINT #2, \"made\"\nCLOSE #2\nRESUME\n", want: "err 53 made"},
		{name: "resume_0", src: on + "A = 0\nPRINT 6 / A\nEND\nH:\nA = 2\nRESUME 0\n", want: "3"},
		{name: "resume_label", src: on + "ERROR 5\nPRINT \"wrong\"\nL:\nPRINT \"label\"\nEND\nH:\nPRINT \"err\"; ERR\nRESUME L\n", want: "err 5 label"},
		{name: "resume_line_number", src: "10 ON ERROR GOTO 100\n20 N = N + 1\n30 IF N < 3 THEN ERROR 5\n40 PRINT N\n50 END\n100 RESUME 20\n", want: "3"},
		{name: "resume_label_from_sub", src: on + "TRY:\nN = N + 1\nIF N < 3 THEN CALL S\nPRINT N\nEND\nH:\nRESUME TRY\nSUB S\nERROR 5\nPRINT \"wrong\"\nEND SUB\n", want: "3"},
		{name: "resume_label_from_gosub", src: on + "GOSUB S\nPRINT \"wrong\"\nL:\nPRINT \"label\"\nEND\nS:\nERROR 5\nRETURN\nH:\nRESUME L\n", want: "label"},
		{name: "resume_label_in_gosub", src: on + "GOSUB S\nPRINT \"back\"\nEND\nS:\nERROR 5\nPRINT \"wrong\"\nL:\nPRINT \"label\"\nRETURN\nH:\nRESUME L\n", want: "label back"},
		{name: "resume_label_out_of_loop", src: on + "FOR I = 1 TO 3\nIF I = 2 THEN ERROR 5\nPRINT I\nNEXT\nL:\nPRINT \"label\"\nEND\nH:\nRESUME L\n", want: "1 label"},
		{name: "error_in_gosub", src: on + "GOSUB S\nPRINT \"back\"\nEND\nS:\nERROR 5\nPRINT \"in s\"\nRETURN\n" + next, want: "err 5 in s back"},
		{name: "error_in_for", src: on + "FOR I = 1 TO 3\nIF I = 2 THEN ERROR 5\nPRINT I\nNEXT I\n" + next, want: "1 err 5 2 3"},
		{name: "error_in_sub", src: on + "CALL S\nPRINT \"back\"\n" + next + "SUB S\nERROR 5\nPRINT \"in s\"\nEND SUB\n", want: "err 5 in s back"},
		{name: "error_in_function", src: on + "PRINT F(0); F(2)\n" + next + "FUNCTION F(X)\nF = 7\nF = 6 / X\nEND FUNCTION\n", want: "err 11 7 3"},
		{name: "error_in_def_fn", src: "DEF FNA(X) = 6 / X\n" + on + "A = FNA(0)\nPRINT \"after\"\n" + next, want: "err 11 after"},
		{name: "on_error_in_sub", src: "CALL S\nERROR 7\nPRINT \"main\"\n" + next + "SUB S\nON ERROR GOTO H\nERROR 5\nPRINT \"in s\"\nEND SUB\n", want: "err 5 in s err 7 main"},
		{name: "two_handlers", src: on + "ERROR 5\nON ERROR GOTO K\nERROR 6\nPRINT \"after\"\n" + next + "K:\nPRINT \"second\"; ERR\nRESUME NEXT\n", want: "err 5 second 6 after"},
		{name: "trapped_open", src: on + "OPEN \"missing.txt\" FOR INPUT AS #1\nPRINT \"after\"\n" + next, want: "err 53 after"},
		{name: "goto_in_handler", src: on + "ERROR 5\nPRINT \"after\"\nEND\nH:\nIF ERR = 5 THEN GOTO K\nPRINT \"wrong\"\nK:\nPRINT \"k\"\nRESUME NEXT\n", want: "k after"},
		{name: "gosub_in_handler", src: on + "ERROR 5\nPRINT \"after\"\nEND\nH:\nGOSUB S\nRESUME NEXT\nS:\nPRINT \"s\"; ERR\nRETURN\n", want: "s 5 after"},
		{name: "end_in_handler", src: on + "ERROR 5\nPRINT \"wrong\"\nEND\nH:\nPRINT \"h\"\nEND\n", want: "h"},
		{name: "handler_at_end", src: on + "ERROR 5\nPRINT \"wrong\"\nEND\nH:\nPRINT \"h\"\n", want: "h"},
		{name: "err_cleared", src: on + "ERROR 5\nPRINT ERR\n" + next, want: "err 5 0"},
		{name: "fault_kinds", src: on + "DIM A(3)\nI = 9\nA(I) = 1\nPRINT 1 / Z\nPRINT 1 MOD Z\nREAD X\nPRINT SQR(-1)\nPRINT \"after\"\n" + next, want: "err 9 err 11 err 11 err 4 err 5 after"},

		// An error in the header of a block: RESUME NEXT skips the block.
		{name: "if_condition", src: on + "IF 1 / Z = 1 THEN\nPRINT \"then\"\nELSE\nPRINT \"else\"\nEND IF\nPRINT \"after\"\n" + next, want: "err 11 after"},
		{name: "if_condition_retry", src: on + "IF 1 / Z = 1 THEN PRINT \"then\" ELSE PRINT \"else\"\nEND\nH:\nZ = 1\nRESUME\n", want: "then"},
		{name: "elseif", src: on + "FOR I = 0 TO 3\nIF I = 0 THEN\nPRINT \"a\"\nELSEIF 6 \\ I = 6 THEN\nPRINT \"b\"\nELSEIF I = 2 THEN\nPRINT \"c\"\nELSE\nPRINT \"d\"\nEND IF\nNEXT\n" + next, want: "a b c d"},
		{name: "while_condition", src: on + "Z = 2\nWHILE 1 / Z > 0\nZ = Z - 1\nPRINT Z\nWEND\nPRINT \"after\"\n" + next, want: "1 0 err 11 after"},
		{name: "do_conditions", src: on + "DO UNTIL 1 / Z = 5\nPRINT \"wrong\"\nLOOP\nDO\nPRINT \"once\"\nLOOP UNTIL 1 / Z = 5\nDO WHILE ABS(N) < 2\nN = N + 1\nLOOP\nDO\nN = N + 1\nLOOP UNTIL ABS(N) = 5\nPRINT N\n" + next, want: "err 11 once err 11 5"},
		{name: "for_bounds", src: on + "FOR I = 1 TO 1 / Z\nPRINT \"wrong\"\nNEXT\nFOR I = ABS(3) TO 1 STEP -1\nPRINT I\nNEXT\n" + next, want: "err 11 3 2 1"},
		{name: "select", src: on + "SELECT CASE 1 / Z\nCASE ELSE\nPRINT \"wrong\"\nEND SELECT\nFOR I = 1 TO 3\nSELECT CASE I\nCASE 1\nPRINT \"one\"\nCASE 2\nEXIT FOR\nCASE ELSE\nPRINT \"wrong\"\nEND SELECT\nNEXT\nPRINT \"after\"\n" + next, want: "err 11 one after"},
		{name: "on_goto", src: on + "ON 1 / Z GOTO A, B\nON 1 / Z GOSUB A, B\nON ABS(2) GOSUB A, B\nON ABS(2) GOTO A, C\nA:\nPRINT \"a\"\nRETURN\nB:\nPRINT \"b\"\nRETURN\nC:\nPRINT \"c\"\n" + next, want: "err 11 err 11 b c"},
		{name: "exit_in_trapped_if", src: on + "FOR I = 1 TO 3\nIF ABS(I) = 2 THEN EXIT FOR\nPRINT I\nNEXT\nPRINT \"after\"\n" + next, want: "1 after"},
	}))
}
