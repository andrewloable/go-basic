package integration

import "testing"

// Statements with optional arguments must stop at ELSE, a colon or a comment.
func TestBehaviourElse(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "else_after_noarg", want: "b c d",
			src: "IF 0 THEN CLOSE ELSE PRINT \"b\"\nIF 0 THEN CLEAR ELSE PRINT \"c\"\nIF 0 THEN FOO ELSE PRINT \"d\"\nSUB FOO\nEND SUB\n"},
		{name: "else_data_colon", want: "abc x",
			src: "READ A$\nPRINT A$\nDATA abc : PRINT \"x\"\n"},
		{name: "else_data_word", want: "x else y",
			src: "READ A$\nPRINT A$\nDATA x else y\n"},
		{name: "else_write_colon", want: "end",
			src: "WRITE: PRINT \"end\"\n"},
		{name: "else_comment", want: "end",
			src: "CLOSE ' all files\nRANDOMIZE ' timer\nCLEAR ' memory\nPRINT \"end\"\n"},
	})
}
