package integration

import "testing"

func TestBehaviourData(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "read_in_sub", want: "7", src: "CALL S\nSUB S\nREAD A\nPRINT A\nEND SUB\nDATA 7\n"},
		{name: "read_shared_position", want: "3", src: "READ A\nCALL S\nREAD B\nPRINT B\nSUB S\nREAD X\nEND SUB\nDATA 1, 2, 3\n"},
		{name: "restore_in_sub", want: "1", src: "READ A\nCALL S\nREAD B\nPRINT B\nSUB S\nRESTORE\nEND SUB\nDATA 1, 2\n"},
		{name: "restore_label_in_function", want: "8", src: "PRINT F(1)\nFUNCTION F(X)\nRESTORE T\nREAD V\nF = V\nEND FUNCTION\nDATA 1\nT:\nDATA 8\n"},
		{name: "read_in_deffn", want: "5", src: "DEF FNR(X)\nREAD V\nFNR = V\nEND DEF\nPRINT FNR(1)\nDATA 5\n"},
		{name: "data_in_sub", want: "4 6", src: "DATA 4\nREAD A, B\nPRINT A; B\nSUB S\nDATA 6\nEND SUB\n"},
		{name: "empty_item_string", want: "[a][][b]", src: "READ A$, B$, C$\nPRINT \"[\" + A$ + \"][\" + B$ + \"][\" + C$ + \"]\"\nDATA a,,b\n"},
		{name: "empty_item_number", want: "1 0 3", src: "B = 9\nREAD A, B, C\nPRINT A; B; C\nDATA 1, ,3\n"},
		{name: "empty_item_first_last", want: "[][x][][y]", src: "READ A$, B$, C$, D$\nPRINT \"[\" + A$ + \"][\" + B$ + \"][\" + C$ + \"][\" + D$ + \"]\"\nDATA ,x,\nDATA y\n"},
		{name: "empty_item_before_colon", want: "[][y]", src: "READ A, B$, C$\nPRINT \"[\" + B$ + \"][\" + C$ + \"]\"\nDATA 1,: DATA y\n"},
	})
}
