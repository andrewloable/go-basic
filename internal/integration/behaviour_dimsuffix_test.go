package integration

import "testing"

// After DIM X AS INTEGER, X% is the same variable as X, and X! is another one.
func TestBehaviourDimSuffix(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "dim_as_suffix", want: "5 0 a", src: "DIM X AS INTEGER, S AS STRING\nX% = 5\nS$ = \"a\"\nPRINT X; X!; S\n"},
		{name: "dim_as_suffix_array", want: "7", src: "DIM A(3) AS LONG\nA&(2) = 7\nPRINT A(2)\n"},
		{name: "dim_shared_suffix", want: "9", src: "DIM SHARED N AS INTEGER\nCALL P\nPRINT N\nSUB P\nN% = 9\nEND SUB\n"},
		{name: "shared_suffix", want: "9", src: "DIM N AS INTEGER\nCALL P\nPRINT N\nSUB P\nSHARED N\nN% = 9\nEND SUB\n"},
		{name: "param_suffix", want: "4", src: "K% = 3\nCALL P(K%)\nPRINT K%\nSUB P(N AS INTEGER)\nN% = N% + 1\nEND SUB\n"},
		{name: "local_not_main", want: "1 6", src: "DIM N AS INTEGER\nN = 1\nCALL P\nPRINT N; 6\nSUB P\nN% = 8\nEND SUB\n"},
	})
}
