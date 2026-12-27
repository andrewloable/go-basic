package integration

import "testing"

// TestBehaviourByRefMix combines by-reference arguments with array bounds
// and overflow, which were developed separately.
func TestBehaviourByRefMix(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "element_with_lower_bound", want: "0 7", src: `DIM A(-2 TO 2)
CALL T(A(-1))
PRINT A(0); A(-1)
SUB T(B)
B = 7
END SUB
`},
		{name: "integer_counter", want: "5", src: `N% = 1
CALL S(N%)
PRINT N%
SUB S(C%)
FOR C% = 1.6 TO 4
NEXT
END SUB
`},
	})
}
