package integration

import "testing"

func TestBehaviourSemFollow(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "dim_in_both_branches", src: `X = 0
IF X THEN
DIM B(3)
ELSE
DIM B(5)
END IF
B(5) = 7
PRINT B(5)
`, want: "7"},
	})
}
