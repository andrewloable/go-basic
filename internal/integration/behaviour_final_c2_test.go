package integration

import "testing"

// The final review: a DIM inside a DEF FN declares nothing in the main program.
func TestBehaviourFinalC2(t *testing.T) {
	const typeT = "TYPE T\nF AS INTEGER\nEND TYPE\n"
	runBehaviour(t, []behaviourCase{
		{name: "record_in_def_fn", want: "3 5", src: typeT + "DEF FNA(X)\nDIM Q AS T\nQ.F = X\nFNA = Q.F\nEND DEF\nQ.F = 3\nPRINT Q.F; FNA(5)\n"},
		{name: "record_in_def_fn_after_use", want: "3 5", src: typeT + "Q.F = 3\nDEF FNA(X)\nDIM Q AS T\nQ.F = X\nFNA = Q.F\nEND DEF\nPRINT Q.F; FNA(5)\n"},
		{name: "record_after_def_fn_line", want: "3 6", src: typeT + "DEF FNA(X) = X + 1\nDIM Q AS T\nQ.F = 3\nPRINT Q.F; FNA(5)\n"},
		{name: "record_after_def_fn_block", want: "3 6", src: typeT + "DEF FNA(X)\nFNA = X + 1\nEND DEF\nDIM Q AS T\nQ.F = 3\nPRINT Q.F; FNA(5)\n"},
	})
}
