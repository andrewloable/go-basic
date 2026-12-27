package integration

import "testing"

// PUT and GET without a record number, LSET and RSET.
func TestBehaviourRandom(t *testing.T) {
	runBehaviour(t, skipVM(vmNoFields, []behaviourCase{
		{name: "put_sequential", src: "OPEN \"s.dat\" FOR RANDOM AS #1 LEN = 4\nFIELD #1, 4 AS A$\nLSET A$ = \"one\"\nPUT #1\nLSET A$ = \"two\"\nPUT #1\nGET #1, 1\nPRINT A$\nCLOSE\n", want: "one"},
		{name: "get_sequential", src: "OPEN \"s.dat\" FOR RANDOM AS #1 LEN = 4\nFIELD #1, 4 AS A$\nLSET A$ = \"one\"\nPUT #1\nLSET A$ = \"two\"\nPUT #1\nLSET A$ = \"3\"\nPUT #1\nGET #1, 1\nGET #1\nPRINT A$; LOC(1); SEEK(1)\n", want: "two 2 3"},
		{name: "put_explicit", src: "OPEN \"s.dat\" FOR RANDOM AS #1 LEN = 4\nFIELD #1, 4 AS A$\nPUT #1, 3\nPUT #1\nPRINT LOF(1) / 4; LOC(1)\n", want: "4 4"},
		{name: "seek_random", src: "OPEN \"s.dat\" FOR RANDOM AS #1 LEN = 4\nFIELD #1, 4 AS A$\nLSET A$ = \"one\"\nPUT #1\nLSET A$ = \"two\"\nPUT #1\nLSET A$ = \"3\"\nPUT #1\nSEEK #1, 2\nGET #1\nPRINT A$\n", want: "two"},
		{name: "put_record_zero", src: "ON ERROR GOTO H\nOPEN \"s.dat\" FOR RANDOM AS #1 LEN = 4\nFIELD #1, 4 AS A$\nN = 0\nPUT #1, N\nPRINT \"not trapped\"\nEND\nH:\nPRINT \"err\"; ERR\nEND\n", want: "err 63"},
		{name: "lset_shows_value", src: "OPEN \"s.dat\" FOR RANDOM AS #1 LEN = 4\nFIELD #1, 4 AS A$\nLSET A$ = \"ab\"\nPRINT \"[\" + A$ + \"]\"\nRSET A$ = \"cd\"\nPRINT \"[\" + A$ + \"]\"\nRSET A$ = \"abcdef\"\nPRINT \"[\" + A$ + \"]\"\n", want: "[ab ] [ cd] [abcd]"},
		{name: "lset_plain_string", src: "A$ = \"12345\"\nLSET A$ = \"ab\"\nPRINT \"[\" + A$ + \"]\"; LEN(A$)\nRSET A$ = \"xy\"\nPRINT \"[\" + A$ + \"]\"; LEN(A$)\nLSET B$ = \"zz\"\nPRINT LEN(B$)\n", want: "[ab ] 5 [ xy] 5 0"},
		{name: "lset_in_sub", src: "SUB S(P$)\nLSET P$ = \"p\"\nL$ = \"123\"\nRSET L$ = \"q\"\nPRINT \"[\" + L$ + \"]\"\nEND SUB\nA$ = \"1234\"\nCALL S(A$)\nPRINT \"[\" + A$ + \"]\"\n", want: "[ q] [p ]"},
		{name: "lset_latest_field", src: "OPEN \"s.dat\" FOR RANDOM AS #1 LEN = 4\nFIELD #1, 4 AS A$\nOPEN \"t.dat\" FOR RANDOM AS #2 LEN = 4\nFIELD #2, 4 AS A$\nLSET A$ = \"x\"\nPUT #2\nPUT #1\nGET #2, 1\nPRINT A$; LOF(1)\n", want: "x 4"},
	}))
}
