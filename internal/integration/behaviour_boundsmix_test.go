package integration

import "testing"

// TestBehaviourBoundsMix combines array bounds and overflow with records, STATIC
// arrays and ON ERROR, which were developed separately.
func TestBehaviourBoundsMix(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "static_array_lower_bound", want: "1 2 3", src: `FOR I = 1 TO 3
CALL S
NEXT
SUB S
STATIC A(-2 TO 2)
A(-2) = A(-2) + 1
PRINT A(-2)
END SUB
`},
		{name: "static_array_variable_bound", want: "1 2", src: `CALL S(-3)
CALL S(-3)
SUB S(L) STATIC
DIM A(L TO 2)
A(L) = A(L) + 1
PRINT A(L)
END SUB
`},
		{name: "record_array_bounds", want: "-1 3 5", src: `TYPE PT
X AS INTEGER
N AS STRING * 4
END TYPE
DIM P(-1 TO 3) AS PT
P(-1).X = 4.6
PRINT LBOUND(P); UBOUND(P); P(-1).X
`},
		{name: "overflow_in_for_is_trapped", vmSkip: vmNoOnError, want: "err 6 done", src: `ON ERROR GOTO H
X = 40000
FOR I% = X TO X
PRINT "no"
NEXT
PRINT "done"
END
H:
PRINT "err"; ERR
RESUME NEXT
`},
		{name: "overflow_in_let_is_trapped", vmSkip: vmNoOnError, want: "err 6 7", src: `ON ERROR GOTO H
A% = 7
X = 40000
A% = X
PRINT A%
END
H:
PRINT "err"; ERR
RESUME NEXT
`},
	})
}
