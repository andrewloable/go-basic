package integration

import "testing"

// TestBehaviourReview2 combines features of the issues about expressions,
// functions and declarations.
func TestBehaviourReview2(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "compare_nested", want: "3 -2 0 -1 9", src: `A% = 5: B% = 3
PRINT 2 - (A% > B%)
PRINT (A% > B%) + (A% <> B%)
PRINT (A% > B%) = (A% < B%)
PRINT "a" < "b" AND "c" >= "c"
DIM C(5)
C(2) = 9
PRINT C(1 - (B% = 3))
`},
		{name: "function_result_exit_in_select_in_for", want: "3 x -1", src: `PRINT Find%(3); Find%(99)
FUNCTION Find%(N%)
Find% = -1
FOR I% = 1 TO 10
SELECT CASE I%
CASE N%
Find% = I%
EXIT FUNCTION
END SELECT
NEXT
PRINT "x"
END FUNCTION
`},
		{name: "exit_three_levels", want: "1 1 end 1 done", src: `FOR I = 1 TO 2
WHILE 1
DO
IF I = 2 THEN EXIT FOR
PRINT I
FOR J = 1 TO 3
SELECT CASE J
CASE 2
EXIT WHILE
CASE ELSE
PRINT J
END SELECT
NEXT J
LOOP
WEND
PRINT "end"; I
NEXT I
PRINT "done"
`},
		{name: "exit_label_before_end_sub", want: "a b", src: `CALL S
PRINT "b"
SUB S
PRINT "a"
DO
FOR I = 1 TO 2
EXIT DO
NEXT I
PRINT "no"
LOOP
END SUB
`},
		{name: "array_and_scalar_as_arguments", want: "1 5 2", src: `A = 1
DIM A(3)
A(2) = 5
PRINT F(A(), A); A(1)
FUNCTION F(B(), C)
PRINT C
F = B(2)
B(1) = 2
END FUNCTION
`},
		{name: "deffn_global_shared_and_local", want: "3 8 9", src: `K = 3
DEF FNA = K
DEF FNB(X) = X + FNA
CALL S
CALL T
CALL U
PRINT FNA
SUB S
SHARED K
PRINT FNA
K = 5
END SUB
SUB T
K = 100
PRINT FNB(3)
END SUB
SUB U
SHARED K
K = 9
END SUB
`},
		{name: "function_division_typed", want: ".3333333333333333 1", src: `N% = 1
D% = 3
PRINT Q#(N%, D%)
IF N% / D% > 0 THEN PRINT N%
FUNCTION Q#(X#, Y#)
Q# = X# / Y#
END FUNCTION
`},
	})
}
