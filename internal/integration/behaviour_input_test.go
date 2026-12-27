package integration

import (
	"strings"
	"testing"
)

func TestBehaviourInput(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "input_two_lines", src: "INPUT A\nINPUT B\nPRINT A + B\n", stdin: "5\n6\n", want: "? ? 11"},
		{name: "input_array", src: "DIM A(3)\nINPUT A(1)\nPRINT A(1)\n", stdin: "5\n", want: "? 5"},
		{name: "input_list", src: "INPUT \"N\"; A, B\nPRINT A + B\n", stdin: "5,6\n", want: "N? 11"},
		// The blank before 5 depends on the PRINT format, which is not tested here.
		{name: "input_comma_prompt", src: "INPUT \"N\", A\nPRINT \"=\"; A\n", stdin: "5\n", want: "N= 5"},
		{name: "line_input_commas", src: "LINE INPUT A$\nPRINT A$\n", stdin: "a,b\n", want: "a,b"},
		{name: "input_no_newline", src: "INPUT A\nPRINT A\n", stdin: "7", want: "? 7"},
		{name: "input_quotes", src: "INPUT A$, B$\nPRINT A$ + \"|\" + B$\n", stdin: "\"a,b\",c\n", want: "? a,b|c"},
		{name: "input_redo", src: "INPUT A, B\nPRINT A + B\n", stdin: "1\nx,2\n1,2,3\n3,4\n",
			want: "? ?Redo from start ? ?Redo from start ? ?Redo from start ? 7"},
		{name: "input_index", src: "DIM A(3)\nINPUT I, A(I)\nPRINT A(2)\n", stdin: "2,7\n", want: "? 7"},
		{name: "input_unset_index", src: "DIM A(3)\nINPUT A(J)\nPRINT A(0)\n", stdin: "7\n", want: "? 7"},
		{name: "input_string_array", src: "DIM A$(2)\nINPUT A$(1)\nLINE INPUT A$(2)\nPRINT A$(1) + A$(2)\n", stdin: "x\ny,z\n", want: "? xy,z"},
		{name: "input_as_types", src: "DIM S AS STRING, N AS INTEGER, T(2) AS STRING\nINPUT S, N, T(1)\nPRINT S + \"|\"; T(1); N * 2\n", stdin: "ab,2.6,cd\n", want: "? ab|cd 6"},
		{name: "input_by_ref", src: "CALL S(X)\nPRINT X\nSUB S (A)\nINPUT A\nEND SUB\n", stdin: "3\n", want: "? 3"},
		{name: "input_loop", src: "FOR I = 1 TO 3\nINPUT A\nS = S + A\nNEXT I\nPRINT S\n", stdin: "1\n2\n3\n", want: "? ? ? 6"},
		{name: "input_end_trapped", vmSkip: vmNoOnError, src: "ON ERROR GOTO H\nINPUT A\nEND\nH:\nPRINT \"err\"; ERR\nEND\n", want: "? err 62"},
		{name: "input_overflow_trapped", vmSkip: vmNoOnError, src: "ON ERROR GOTO H\nINPUT A%\nEND\nH:\nPRINT \"err\"; ERR\nEND\n", stdin: "40000\n", want: "? err 6"},
	})
}

// At the end of the input the program ends with an error; it does not loop.
func TestBehaviourInputPastEnd(t *testing.T) {
	for name, src := range map[string]string{
		"input":      "DO\nINPUT A\nLOOP\n",
		"redo":       "INPUT A, B\n",
		"line_input": "DO\nLINE INPUT A$\nLOOP\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, stderr, code := execBasic(t, buildBasic(t, src), "1\n")
			if code != 1 || !strings.Contains(stderr, "Error 62: Input past end") {
				t.Errorf("exit code %d, stderr %q; want 1 and Error 62", code, stderr)
			}
		})
	}
}
