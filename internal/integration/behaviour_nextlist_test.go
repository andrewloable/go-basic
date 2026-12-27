package integration

import "testing"

func TestBehaviourNextList(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "next_list", src: "FOR I = 1 TO 2\nFOR J = 1 TO 2\nPRINT I; J\nNEXT J, I\nPRINT \"end\"\n", want: "1 1 1 2 2 1 2 2 end"},
		{name: "next_list_three", src: "FOR I = 1 TO 2\nFOR J = 1 TO 2\nFOR K = 1 TO 2\nPRINT \"x\"\nNEXT K, J, I\nPRINT \"end\"\n", want: "x x x x x x x x end"},
		{name: "next_list_partial", src: "FOR I = 1 TO 2\nFOR J = 1 TO 2\nFOR K = 1 TO 2\nPRINT \"x\"\nNEXT K, J\nPRINT I\nNEXT I\nPRINT \"end\"\n", want: "x x x x 1 x x x x 2 end"},
		{name: "next_list_one_line", src: "FOR I = 1 TO 2: FOR J = 1 TO 2: PRINT I; J: NEXT J, I: PRINT \"end\"\n", want: "1 1 1 2 2 1 2 2 end"},
	})
}
