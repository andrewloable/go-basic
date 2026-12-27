package integration

import "testing"

func TestBehaviourGotoOverBlock(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "goto_over_for", src: `A = 1
IF A = 1 THEN GOTO L2
FOR I = 1 TO 2
PRINT I
NEXT
L2:
PRINT "done"
`, want: "done"},
		{name: "goto_over_select", src: `A = 1
IF A = 1 THEN GOTO L2
SELECT CASE A
CASE 1
PRINT "one"
CASE ELSE
PRINT "other"
END SELECT
L2:
PRINT "done"
`, want: "done"},
		{name: "counter_after_loop", src: "FOR I = 1 TO 3\nNEXT\nPRINT I\n", want: "4"},
		{name: "goto_out_of_for", src: `FOR I = 1 TO 5
IF I = 3 THEN GOTO D
PRINT I
NEXT
D:
PRINT "d"
`, want: "1 2 d"},
		{name: "select_only_else", src: `A = 1
SELECT CASE A
CASE ELSE
PRINT "else"
END SELECT
`, want: "else"},
	})
}

func TestBehaviourGosub(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "gosub_nested", src: `GOSUB A
PRINT "back main"
END
A:
PRINT "in A"
GOSUB B
PRINT "back in A"
RETURN
B:
PRINT "in B"
RETURN
`, want: "in A in B back in A back main"},
		{name: "gosub_in_if", src: `A = 1
IF A = 1 THEN GOSUB S1
PRINT "back"
END
S1:
PRINT "sub"
RETURN
`, want: "sub back"},
		{name: "gosub_in_for", src: `FOR I = 1 TO 2
GOSUB S
NEXT
END
S:
PRINT I
RETURN
`, want: "1 2"},
		{name: "on_gosub_in_for", src: `FOR I = 1 TO 3
ON I GOSUB X1, X2
NEXT
END
X1:
PRINT "one"
RETURN
X2:
PRINT "two"
RETURN
`, want: "one two"},
		{name: "gosub_early_return", src: `FOR I = 1 TO 2
GOSUB S
NEXT
END
S:
IF I = 1 THEN RETURN
PRINT "tail"
RETURN
`, want: "tail"},
		{name: "gosub_goto_inside", src: `GOSUB S
PRINT "back"
END
S:
PRINT "s"
GOTO T
PRINT "skipped"
RETURN
T:
PRINT "t"
RETURN
`, want: "s t back"},
		{name: "gosub_line_numbers", src: `10 GOSUB 100
20 PRINT "back"
30 END
100 N = N + 1
110 IF N < 3 THEN GOTO 100
120 PRINT N
130 RETURN
`, want: "3 back"},
		{name: "gosub_recursive", src: `N = 3
GOSUB S
PRINT "end"
END
S:
IF N = 0 THEN RETURN
PRINT N
N = N - 1
GOSUB S
RETURN
`, want: "3 2 1 end"},
		// The code between S and its loop end belongs to another part of the
		// program, so its GOTO does not leave the subroutine.
		{name: "gosub_skips_unreachable", src: `GOTO Main
Again:
PRINT "again"
END
Main:
GOSUB S
GOTO Other
S:
N = N + 1
IF N = 3 THEN RETURN
GOTO S
Other:
PRINT N
GOTO Again
RETURN
`, want: "3 again"},
		{name: "gosub_in_sub", src: `CALL S
END
SUB S
GOSUB L
PRINT "back"
EXIT SUB
L:
PRINT "L"
RETURN
END SUB
`, want: "L back"},
		// EXIT SUB inside a subroutine leaves the SUB, also from two levels.
		{name: "exit_sub_in_gosub", src: `CALL S
PRINT "main"
END
SUB S
GOSUB L
PRINT "wrong 1"
EXIT SUB
L:
GOSUB M
PRINT "wrong 2"
RETURN
M:
PRINT "M"
EXIT SUB
RETURN
END SUB
`, want: "M main"},
		{name: "error_handler_in_region", src: `GOSUB S
PRINT "back"
END
S:
ON ERROR GOTO H
IF N = 1 THEN GOTO H
ERROR 5
PRINT "wrong"
RETURN
H:
PRINT "handler"
RETURN
`, want: "handler back"},
		{name: "goto_in_case_else", src: `A = 1
SELECT CASE A
CASE 2
PRINT "two"
CASE ELSE
GOTO D
END SELECT
PRINT "wrong"
D:
PRINT "d"
`, want: "d"},
	})
}

// A RETURN that is reached without a GOSUB, and an ERROR in a subroutine whose
// handler is outside it, stop the program.
func TestBehaviourGosubFatal(t *testing.T) {
	for name, src := range map[string]string{
		"return_without_gosub": "PRINT \"a\"\nRETURN\n",
		"handler_outside":      "ON ERROR GOTO H\nPRINT \"a\"\nGOSUB S\nEND\nH:\nPRINT \"h\"\nEND\nS:\nERROR 5\nRETURN\n",
	} {
		t.Run(name, func(t *testing.T) {
			stdout, _, code := execBasic(t, buildBasic(t, src), "")
			if code == 0 || norm(stdout) != "a" {
				t.Errorf("exit code %d, stdout %q; want a failure after \"a\"", code, stdout)
			}
		})
	}
}
