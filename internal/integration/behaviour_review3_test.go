package integration

import "testing"

// Combinations of file statements, runtime errors and ON ERROR handlers.
func TestBehaviourReview3(t *testing.T) {
	const h = "END\nH:\nPRINT \"err\"; ERR\nRESUME NEXT\n"
	const on = "ON ERROR GOTO H\n"
	runBehaviour(t, []behaviourCase{
		// EOF of a file that is not open must not make the loop endless.
		{name: "failed_open_then_eof_loop", vmSkip: vmNoOnError, src: on + "OPEN \"x\" FOR INPUT AS #1\nWHILE NOT EOF(1)\nLINE INPUT #1, A$\nWEND\nCLOSE #1\nPRINT \"end\"\n" + h, want: "err 53 err 52 end"},
		{name: "record_retry", vmSkip: vmNoOnError, src: on + "OPEN \"r\" AS #1 LEN = 1\nFIELD #1, 1 AS A$\nLSET A$ = \"a\"\nPUT #1\nLSET A$ = \"b\"\nPUT #1\nR = -1\nGET #1, R\nPRINT LOC(1); A$\nEND\nH:\nPRINT \"err\"; ERR\nR = 2\nRESUME\n", want: "err 63 2 b"},
		{name: "put_after_get", vmSkip: vmNoFields, src: "OPEN \"s\" FOR RANDOM AS #1 LEN = 2\nFIELD #1, 2 AS A$\nLSET A$ = \"aa\"\nPUT #1\nLSET A$ = \"xx\"\nPUT #1\nGET #1, 1\nLSET A$ = \"bb\"\nPUT #1\nLSET A$ = \"cc\"\nPUT #1\nPRINT LOF(1)\nFOR I = 1 TO 3\nGET #1, I\nPRINT A$\nNEXT\n", want: "6 aa bb cc"},
		{name: "write_loop_goes_on", vmSkip: vmNoOnError, src: on + "OPEN \"a\" FOR OUTPUT AS #1\nFOR I = 1 TO 2\nPRINT #1, CHR$(96 + I)\nIF I = 1 THEN X = 1 / Z\nNEXT\nCLOSE\nOPEN \"a\" FOR INPUT AS #1\nWHILE NOT EOF(1)\nINPUT #1, A$\nPRINT A$\nWEND\n" + h, want: "err 11 a b"},
		{name: "exit_sub_in_gosub", vmSkip: vmNoOnError, src: on + "CALL S\nPRINT \"back\"\n" + h + "SUB S\nGOSUB G\nPRINT \"wrong\"\nEXIT SUB\nG:\nERROR 5\nIF ABS(1) = 1 THEN EXIT SUB\nRETURN\nEND SUB\n", want: "err 5 back"},
		{name: "goto_out_of_nested_blocks", vmSkip: vmNoOnError, src: on + "FOR I = 1 TO 3\nWHILE ABS(1) = 1\nSELECT CASE I\nCASE 1\nPRINT I\nEXIT WHILE\nCASE 2\nX = 1 / Z\nGOTO OUT1\nEND SELECT\nWEND\nNEXT\nOUT1:\nPRINT \"out\"\n" + h, want: "1 err 11 out"},
		{name: "handler_changes_handler", vmSkip: vmNoOnError, src: "ON ERROR GOTO H1\nERROR 5\nERROR 6\nPRINT \"end\"\nEND\nH1:\nPRINT \"h1\"\nON ERROR GOTO H2\nRESUME NEXT\nH2:\nPRINT \"h2\"; ERR\nRESUME NEXT\n", want: "h1 h2 6 end"},
	})
}
