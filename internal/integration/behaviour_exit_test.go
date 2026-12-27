package integration

import "testing"

// EXIT leaves the loop that it names, through any other loop or SELECT.
func TestBehaviourExit(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "exit_for_in_select", src: "FOR I = 1 TO 5\nSELECT CASE I\nCASE 3\nEXIT FOR\nEND SELECT\nPRINT I\nNEXT I\n", want: "1 2"},
		{name: "exit_for_in_while", src: "FOR I = 1 TO 3\nWHILE 1\nEXIT FOR\nWEND\nPRINT \"in\"\nNEXT\nPRINT \"after\"\n", want: "after"},
		{name: "exit_do_in_for", src: "DO\nFOR I = 1 TO 3\nEXIT DO\nNEXT\nPRINT \"x\"\nLOOP\nPRINT \"y\"\n", want: "y"},
		{name: "exit_inner_for", src: "FOR I = 1 TO 2\nFOR J = 1 TO 5\nIF J = 2 THEN EXIT FOR\nPRINT I; J\nNEXT J\nNEXT I\n", want: "1 1 2 1"},
		{name: "exit_while_in_do", src: "A = 0\nWHILE A < 5\nA = A + 1\nDO\nIF A = 3 THEN EXIT WHILE\nEXIT DO\nLOOP\nPRINT A\nWEND\nPRINT \"end\"; A\n", want: "1 2 end 3"},
		{name: "exit_loop_in_select", src: "DO\nN = N + 1\nSELECT CASE N\nCASE 2\nEXIT LOOP\nEND SELECT\nPRINT N\nLOOP\nWHILE 1\nSELECT CASE N\nCASE 2\nEXIT LOOP\nEND SELECT\nWEND\nPRINT \"end\"\n", want: "1 end"},
		{name: "exit_loop_in_case", src: "SELECT CASE 1\nCASE 1\nDO WHILE 1\nFOR I = 1 TO 2\nEXIT DO\nNEXT I\nLOOP\nCASE 2\nPRINT \"no\"\nEND SELECT\nPRINT \"end\"\n", want: "end"},
		{name: "exit_in_gosub", src: "FOR I = 1 TO 2\nGOSUB Part\nPRINT I\nNEXT I\nEND\nPart:\nFOR J = 1 TO 5\nSELECT CASE J\nCASE 2\nEXIT FOR\nEND SELECT\nPRINT \"j\"; J\nNEXT J\nRETURN\n", want: "j 1 1 j 1 2"},
		{name: "exit_in_sub", src: "FOR I = 1 TO 2\nCALL Part(I)\nNEXT I\nSUB Part(N)\nFOR J = 1 TO 5\nWHILE 1\nEXIT FOR\nWEND\nNEXT J\nGOSUB Inner\nPRINT N; J\nEXIT SUB\nInner:\nDO\nFOR K = 1 TO 3\nEXIT DO\nNEXT K\nLOOP\nRETURN\nEND SUB\n", want: "1 1 2 1"},
	})
}
