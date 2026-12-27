package integration

import "testing"

func TestBehaviourSyntax(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "syntax_comments_and_numbers", src: `IF 1 THEN ' note
PRINT "a"
END IF
10 A = 1
20 SELECT CASE A ' note

' comment
30 CASE 1
40 PRINT "one"
50 END SELECT
60 IF A = 1 GOTO 80
70 PRINT "no"
80 PRINT "end"
`, want: "a one end"},
		{name: "numbered_block_lines", src: `10 FOR I = 1 TO 2
20 IF I = 1 THEN REM first
30 PRINT "a"
40 ELSE ' second
50 PRINT "b"
60 END IF
70 SELECT CASE I
80 CASE 1
90 PRINT "one"
100 CASE ELSE
110 PRINT "other"
120 END SELECT
130 NEXT I
140 WHILE N < 1
150 N = N + 1
160 WEND
170 DO
180 N = N + 1
190 LOOP UNTIL N > 2
200 PRINT N
`, want: "a one b other 3"},
		{name: "if_goto_else", src: `A = 2
IF A = 1 GOTO L1 ELSE PRINT "else"
IF A = 2 GOTO L2 ELSE PRINT "no"
L1:
PRINT "one"
L2:
PRINT "two"
`, want: "else two"},
		{name: "data_apostrophe", src: "READ A$\nPRINT A$\nDATA it's\n", want: "it's"},
		{name: "data_text", src: "FOR I = 1 TO 5\nREAD A$\nPRINT A$\nNEXT\nREAD N\nPRINT N\n" +
			"DATA 10 Main St, a-b, 'tis, end if , \"q\" ' note, x\nDATA -5 ' note\n",
			want: "10 Main St a-b 'tis end if q -5"},
		{name: "same_label_in_two_subs", src: `CALL A
CALL B
END
SUB A
GOTO L
PRINT "no"
L:
PRINT "A"
END SUB
SUB B
GOTO L
PRINT "no"
L:
PRINT "B"
END SUB
`, want: "A B"},
	})
}
