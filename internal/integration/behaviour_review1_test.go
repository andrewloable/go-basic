package integration

import "testing"

// TestBehaviourReview1 combines features that were fixed by different issues.
func TestBehaviourReview1(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "gosub_in_inline_if_in_for_mixed_case", src: `FOR i = 1 TO 3
PRINT I
IF I MOD 2 = 0 THEN GOSUB Even ELSE GOSUB ODD: GOTO Nx
Nx:
NEXT
PRINT "done"
END
odd: PRINT "odd": RETURN
EVEN: PRINT "even": RETURN
`, want: "1 odd 2 even 3 odd done"},
		{name: "same_gosub_label_in_main_and_sub", src: `GOSUB L
CALL P
GOSUB l
END
L: PRINT "m": RETURN
SUB P
GOSUB L
EXIT SUB
L: PRINT "p": RETURN
END SUB
`, want: "m p m"},
		{name: "two_subroutines_share_return", src: `GOSUB A1
GOSUB B1
PRINT "e"
END
A1:
PRINT "a"
GOTO R1
B1:
PRINT "b"
R1:
PRINT "r"
RETURN
`, want: "a r b r e"},
		{name: "sub_call_without_call_in_inline_else", src: `A = 3
IF A = 1 THEN
PRINT "a"
ELSEIF A = 3 THEN
GOSUB cc
END IF
IF A = 1 THEN Emit "x" ELSE EMIT "y"
END
CC: PRINT "c": RETURN
SUB emit (S$)
PRINT s$
END SUB
`, want: "c y"},
		{name: "goto_over_select_and_nested_for", src: `10 IF N = 0 THEN 60
20 FOR I = 1 TO 2: FOR J = 1 TO 2
30 PRINT I: NEXT J: NEXT I
40 SELECT CASE N
CASE 1: PRINT "one"
55 END SELECT
60 PRINT "end"
`, want: "end"},
	})
}
