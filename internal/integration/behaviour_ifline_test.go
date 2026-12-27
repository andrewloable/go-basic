package integration

import "testing"

func TestBehaviourInlineIf(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "if_colon_false", src: "A = 1\nIF A = 2 THEN PRINT \"x\": PRINT \"y\"\nIF A = 2 THEN PRINT \"p\" ELSE PRINT \"q\": PRINT \"r\"\nPRINT \"end\"\n", want: "q r end"},
		{name: "if_colon_true", src: "A = 2\nIF A = 2 THEN PRINT \"x\": PRINT \"y\"\n", want: "x y"},
		{name: "if_then_line", src: "IF 1 THEN 50\nPRINT \"skipped\"\n50 PRINT \"fifty\"\n", want: "fifty"},
		{name: "if_else_line", src: "IF 0 THEN 60 ELSE 70\n60 PRINT \"sixty\"\n70 PRINT \"seventy\"\n", want: "seventy"},
		{name: "if_end", src: "IF 1 = 2 THEN PRINT \"bye\": END\nPRINT \"alive\"\n", want: "alive"},
		{name: "if_inline_for", src: "IF 1 THEN FOR I = 1 TO 2: PRINT I: NEXT\nPRINT \"z\"\n", want: "1 2 z"},
		{name: "if_nested_else", src: "IF 1 THEN IF 0 THEN PRINT \"a\" ELSE PRINT \"b\": PRINT \"c\"\nPRINT \"z\"\n", want: "b c z"},
		{name: "if_bare_print_else", src: "IF 1 THEN PRINT ELSE PRINT \"b\"\nIF 0 THEN PRINT \"a\"; ELSE PRINT \"c\"\nPRINT \"z\"\n", want: "c z"},
	})
}
