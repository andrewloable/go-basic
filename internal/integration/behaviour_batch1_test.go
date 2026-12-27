package integration

import "testing"

// Combinations of the control-flow fixes: single-line IF, GOSUB, GOTO, names.
func TestBehaviourBatch1(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "gosub_after_colon", want: "sub 2 end",
			src: "A = 1\nIF A = 2 THEN B = 9: GOSUB 100\nIF A = 1 THEN B = 2: gosub 100\nPRINT \"end\"\nEND\n100 PRINT \"sub\"; b\nRETURN\n"},
	})
}
