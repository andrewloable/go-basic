package integration

import "testing"

// Differences to PC-BASIC that the first review round found.
func TestBehaviourRound1(t *testing.T) {
	const files = "no random files"
	runBehaviour(t, []behaviourCase{
		{name: "r1_get_past_end", vmSkip: files, want: "0 0 65 0",
			src: "OPEN \"V\" FOR RANDOM AS #1 LEN=2\nFIELD #1,2 AS A$\nGET #1,1\nPRINT CVI(A$); ASC(A$);\nLSET A$=\"A\": PUT #1,1: CLOSE\n" +
				"OPEN \"W\" FOR OUTPUT AS #1: PRINT #1,\"A\";: CLOSE\nOPEN \"W\" FOR RANDOM AS #1 LEN=2\nFIELD #1,1 AS A$,1 AS B$\nGET #1,1: PRINT ASC(A$); ASC(B$)\n"},
		{name: "r1_step_0", want: "1 4 7 10",
			src: "S=0: FOR I=1 TO 5 STEP S: PRINT I;: I=I+3: NEXT: PRINT I;\nFOR I=10 TO 1 STEP S: PRINT \"no\": NEXT\nPRINT I\n"},
		{name: "r1_unary_plus", want: "5 15 -5 1 4 5", src: "X=+5: PRINT X; 3*+5; -+5; 3-+2; 2^+2;\nPRINT +X\n"},
		{name: "r1_ctrl_z", want: "1 A", src: "OPEN \"F\" FOR OUTPUT AS #1: PRINT #1,\"A\": PRINT #1,CHR$(26);\"B\": CLOSE\n" +
			"OPEN \"F\" FOR INPUT AS #1\nWHILE NOT EOF(1): LINE INPUT #1,A$: N=N+1: WEND\nPRINT N; A$\n"},
		{name: "r1_val_blanks", want: "1000 -5 3.5 100000 5 12 0 15",
			src: "PRINT VAL(\"1 000\"); VAL(\"- 5\"); VAL(\"3 . 5\"); VAL(\"1E 5\"); VAL(CHR$(10)+\"5\"); VAL(\"12x4\"); VAL(\" \"); VAL(\"&H F\")\n"},
		{name: "r1_cr_lines", want: "1|2|3|", src: "OPEN \"F\" FOR OUTPUT AS #1: PRINT #1,\"1\"+CHR$(13)+\"2\"+CHR$(13)+\"3\": CLOSE\n" +
			"OPEN \"F\" FOR INPUT AS #1\nWHILE NOT EOF(1): LINE INPUT #1,A$: PRINT A$; \"|\";: WEND\n"},
		{name: "r1_operators", want: "a b c d e f g",
			src: "X=5\nIF X=>5 THEN PRINT \"a \";\nIF X=<5 THEN PRINT \"b \";\nIF X><4 THEN PRINT \"c \";\nIF X < = 5 THEN PRINT \"d \";\nIF X > = 5 THEN PRINT \"e \";\nIF X < > 5 THEN PRINT \"no\";\n" +
				"SELECT CASE X\nCASE IS =>6: PRINT \"no\";\nCASE IS =<5: PRINT \"f \";\nEND SELECT\nA=X=5: IF A THEN PRINT \"g\"\n"},
		{name: "r1_using_plus", want: "+1 +2 +0- -5.00+", src: "PRINT USING \"+##+##\";1;2;\nPRINT USING \"+##-\";0;\nPRINT USING \"+##.##+\";-5\n"},
		{name: "r1_hex_long", want: "FFFF FFFEEE90 7FFFFFFF 100000", src: "PRINT HEX$(-1); \" \"; HEX$(-70000); \" \"; HEX$(2147483647); \" \"; OCT$(32768)\n"},
		{name: "r1_errors", vmSkip: "ON ERROR", want: "5 6 6 6 6",
			src: "ON ERROR GOTO H\nA$=STRING$(3,\"\")\nX=VAL(\"1E400\")\nA$=HEX$(1E10)\nX=VAL(\"&HFFFFFFFFF\")\nA$=OCT$(-3E9)\nEND\nH: PRINT ERR;: RESUME NEXT\n"},
		{name: "r1_loc", want: "0 1", src: "OPEN \"F\" FOR OUTPUT AS #1: PRINT #1,\"A\";: PRINT LOC(1);: PRINT #1,STRING$(128,\"x\");: PRINT LOC(1)\n"},
	})
}
