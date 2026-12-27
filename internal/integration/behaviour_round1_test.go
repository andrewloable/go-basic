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

func TestBehaviourRound2(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "devices", want: "hi 5 lpt x", src: "OPEN \"SCRN:\" FOR OUTPUT AS #1\nPRINT #1, \"hi\"; 5\nCLOSE\nOPEN \"lpt1:\" AS #2\nPRINT #2, \"lpt\"\nCLOSE #2\n" +
			"OPEN \"NUL\" FOR OUTPUT AS #3: PRINT #3, \"gone\": CLOSE\nPRINT \"x\"\n"},
		{name: "paths", vmSkip: "the VM has no MKDIR", want: "in 76", src: "MKDIR \"SUB1\"\nOPEN \".\\SUB1\\F.TXT\" FOR OUTPUT AS #1: PRINT #1, \"in\": CLOSE\n" +
			"CHDIR \"SUB1\": OPEN \"F.TXT\" FOR INPUT AS #1: INPUT #1, A$: CLOSE: CHDIR \"..\"\nPRINT A$;\nON ERROR GOTO H\nOPEN \"NO\\F.TXT\" FOR OUTPUT AS #1\nEND\nH: PRINT ERR\nEND\n"},
		{name: "width_and_pcopy", want: "ok", src: "WIDTH LPRINT 132\nWIDTH #1, 80\nWIDTH ,43\nWIDTH 80, 25\nPCOPY 1, 0\nPRINT \"ok\"\n"},
		{name: "paint_color_once", vmSkip: vmNoGraphics, want: "1 5 0", src: "DECLARE FUNCTION F%()\nSCREEN 9\nCIRCLE (100,100),50,5\nPAINT (100,100), F%\nPRINT N%; POINT(100,100); POINT(400,300)\nEND\n" +
			"FUNCTION F%\nSHARED N%\nN% = N% + 1\nF% = 4 + N%\nEND FUNCTION\n"},
		{name: "data_text", vmSkip: "the VM keeps only the value", want: "007|.5|1.50|3E2|12#|- 5|1. 7 .5 1.5 300 12 -5", src: "READ A$,B$,C$,D$,E$,F$,G$\n" +
			"PRINT A$;\"|\";B$;\"|\";C$;\"|\";D$;\"|\";E$;\"|\";F$;\"|\";G$;\nRESTORE\nREAD A,B,C,D,E,F: PRINT A;B;C;D;E;F\n" +
			"DATA 007, .5, 1.50, 3E2, 12#, - 5, 1. ' comment\n"},
		{name: "small_d_exponent", want: ".0015 100000", src: "X#=1.5d-3: READ Y#: PRINT X#; Y#\nDATA 1d5\n"},
		{name: "input_empty_line", want: "a|b| 5 6 7", src: "OPEN \"F\" FOR OUTPUT AS #1: PRINT #1,\"a\": PRINT #1,\"\": PRINT #1,\"b\": PRINT #1,\"\": PRINT #1,5;6: PRINT #1,7: CLOSE\n" +
			"OPEN \"F\" FOR INPUT AS #1: INPUT #1,A$,B$,O,P,Q\nPRINT A$;\"|\";B$;\"|\";O;P;Q\n"},
		{name: "constant_mod", vmSkip: vmNoSingle, want: "6 2.645751 5 4 6", src: "D!=5\nPRINT D!+(1-5 MOD (.5*1.5)); SQR(10-7 MOD (2.5*1.5)); D!+100000*100000*(5 MOD .75)*100000; 7\\2+1; 2*(7 MOD 4)\n"},
		{name: "tab_at_the_end", exact: true, want: "a        b   c\n", src: "PRINT \"a\"; TAB(10)\nPRINT \"b\"; SPC(3)\nPRINT \"c\"\n"},
		{name: "using_details", want: "\\ab\\ 5 abcd 0.10000000000000000000 5", vmSkip: vmNoOnError, src: "PRINT USING \"\\ab\\ #\"; 5;: PRINT USING \" \\  \\ \"; \"abcdef\";\n" +
			"PRINT USING \"#.####################\"; .1#;\nON ERROR GOTO H\nPRINT USING STRING$(25,\"#\"); 1\nEND\nH: PRINT ERR\n"},
	})
}

func TestBehaviourRound3(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "own_names", vmSkip: "the VM has no procedures of its own with these names", want: "<ab>-77 101/8 9 delay 7 incr 3 4", src: "DECLARE FUNCTION Trim$ (S$)\nDECLARE FUNCTION Log10 (X)\nDECLARE FUNCTION Bin$ (N%, W%)\nDECLARE SUB Delay (Ms%)\n" +
			"PRINT Trim$(\"ab\"); Log10(100); Bin$(5, 8);\nPRINT CEIL(8.5);\nDelay 7\nIncr 3\nDecr = 4: PRINT Decr\nEND\n" +
			"FUNCTION Trim$ (S$)\nTrim$ = \"<\" + S$ + \">\"\nEND FUNCTION\nFUNCTION Log10 (X)\nLog10 = -77\nEND FUNCTION\n" +
			"FUNCTION Bin$ (N%, W%)\nBin$ = \"101/\" + LTRIM$(STR$(W%))\nEND FUNCTION\nSUB Delay (Ms%)\nPRINT \"delay\"; Ms%;\nEND SUB\nSUB Incr (N)\nPRINT \"incr\"; N;\nEND SUB\n"},
		{name: "resume_then_return", vmSkip: vmNoOnError, want: "SUB TRAP 250 60 BACK END", src: "10 ON ERROR GOTO 100\n20 GOSUB 50\n30 PRINT \"BACK \";\n40 GOTO 200\n50 PRINT \"SUB \";\n" +
			"60 ERROR 250\n80 RETURN\n100 PRINT \"TRAP\"; ERR; ERL;\n110 RESUME 120\n120 RETURN\n200 PRINT \"END\"\n"},
		{name: "resume_try_again", vmSkip: vmNoOnError, want: "try 1 bad try 2 ok back", src: "ON ERROR GOTO H\nGOSUB Ask\nPRINT \"back\"\nEND\nAsk:\nN = N + 1: PRINT \"try\"; N;\nIF N = 1 THEN ERROR 5\n" +
			"PRINT \"ok \";\nRETURN\nAgain: PRINT \"bad \";\nGOTO Ask\nH: RESUME Again\n"},
		{name: "def_fn_shared", vmSkip: "the VM has no multi-line DEF FN", want: "105 105 4", src: "DIM R%(3): R%(2) = 4\nDEF FNA(n)\nLOCAL i\nSHARED K, R%()\nK = K + n\ni = R%(2)\nFNA = K\nEND DEF\n" +
			"DEF FNB\nSHARED R%()\nFNB = R%(2)\nEND DEF\nK = 5\nX = FNA(100): PRINT X; K; FNB\n"},
		{name: "pmap_is_single", vmSkip: vmNoGraphics, want: "-1.408451", src: "SCREEN 2: WINDOW (-4,-3)-(4,3): PRINT PMAP(207,2)\n"},
		{name: "timer_ticks", vmSkip: "the clock is in the runtime", want: "ok", src: "T0 = TIMER\nFOR I = 1 TO 9: T = TIMER: WHILE TIMER = T: WEND: NEXT\nD = TIMER - T0\n" +
			"IF D > .4 AND D < 2 THEN PRINT \"ok\" ELSE PRINT D\n"},
		{name: "erl_after_call", vmSkip: vmNoOnError, want: "11 20 11 30 11 40 11 50", src: "10 ON ERROR GOTO 900\n20 GOSUB 100: X = 1 / A\n30 CALL S: X = 1 / A\n40 Y = F(1): X = 1 / A\n" +
			"45 A = 1\n50 WHILE 1 / A > 0\n60 A = 0\n70 WEND\n90 END\n100 X = 0\n105 RETURN\n900 PRINT ERR; ERL;\n910 RESUME NEXT\n" +
			"SUB S\n510 X = 1\nEND SUB\nFUNCTION F(N)\n610 F = N\nEND FUNCTION\n"},
		{name: "mid_of_field", vmSkip: "the VM has no FIELD", want: "aXYdefgh|aXYd|aXYdZZZZ|ZZZZ|aXYdZZZZ", src: "OPEN \"M.DAT\" FOR RANDOM AS #2 LEN = 8\nFIELD #2, 8 AS A$\nFIELD #2, 4 AS B$, 4 AS C$\nLSET A$ = \"abcdefgh\"\n" +
			"MID$(B$, 2, 2) = \"XY\": PRINT A$; \"|\"; B$; \"|\";\nMID$(A$, 5) = \"ZZZZ\": PRINT A$; \"|\"; C$; \"|\";\nPUT #2, 1: LSET A$ = \"\": GET #2, 1: PRINT A$\n"},
		{name: "input_blanks", want: "abc|x|y|q  |z|", src: "OPEN \"S\" FOR OUTPUT AS #1: PRINT #1, \"abc   \": PRINT #1, \"x  ,y\": WRITE #1, \"q  \": PRINT #1, \"z  \";: CLOSE\n" +
			"OPEN \"S\" FOR INPUT AS #1: INPUT #1, A$, B$, C$, D$, E$: PRINT A$; \"|\"; B$; \"|\"; C$; \"|\"; D$; \"|\"; E$; \"|\"\n"},
		{name: "restore", want: "2 2 3 3 3 1", src: "RESTORE 30\nREAD A: PRINT A;\nRESTORE Two\nREAD A: PRINT A;\nRESTORE One\nREAD A: PRINT A;\nRESTORE Uno\nREAD A: PRINT A;\n" +
			"RESTORE 45\nREAD A: PRINT A;\nRESTORE\nREAD A: PRINT A\nEND\n20 DATA 1\n30 REM second\nTwo:\n40 DATA 2\nOne:\nUno:\n45 PRINT\n50 DATA 3\n"},
		{name: "restore_after_the_data", vmSkip: vmNoOnError, want: "4", src: "ON ERROR GOTO H\nRESTORE Last\nREAD A\nPRINT \"wrong\"\nEND\nDATA 1\nLast:\nEND\nH: PRINT ERR\n"},
		{name: "access", vmSkip: vmNoOnError, want: "75 75 75 75 5 55 ok 5", src: "ON ERROR GOTO H\nOPEN \"F\" FOR OUTPUT AS #1: PRINT #1, \"abcdefgh\": CLOSE\n" +
			"OPEN \"F\" FOR BINARY ACCESS READ AS #1: PUT #1, 1, A%: CLOSE\nOPEN \"F\" FOR BINARY ACCESS WRITE AS #1: GET #1, 1, A%: CLOSE\n" +
			"OPEN \"F\" FOR RANDOM ACCESS READ AS #1 LEN = 4: PUT #1, 1, A%: CLOSE\nOPEN \"F\" FOR RANDOM ACCESS WRITE AS #1 LEN = 4: GET #1, 1: CLOSE\n" +
			"OPEN \"F\" FOR RANDOM AS #1 LEN = 0\nCLOSE\nOPEN \"F\" FOR INPUT AS #1: OPEN \"F\" FOR INPUT AS #1\nRESET\nOPEN \"F\" FOR INPUT AS #1: PRINT \"ok\";: CLOSE\nPCOPY = 5: PRINT PCOPY\nEND\n" +
			"H: PRINT ERR;\nRESUME NEXT\n"},
		{name: "backslash_paths", vmSkip: "the VM has no MKDIR", want: "53 76", src: "MKDIR \"D\"\nOPEN \"D\\A\" FOR OUTPUT AS #1: CLOSE\nNAME \"D\\A\" AS \"D\\B\"\nKILL \"D\\B\"\nMKDIR \"D\\E\"\nRMDIR \"D\\E\"\n" +
			"ON ERROR GOTO H\nOPEN \"D/B\" FOR INPUT AS #1\nCHDIR \"D/E\"\nEND\nH: PRINT ERR;\nRESUME NEXT\n"},
		{name: "cls_resets_draw", vmSkip: vmNoGraphics, want: "15 0", src: "SCREEN 9\nDRAW \"C5S8A1\": CLS\nDRAW \"BM100,100R10\": PRINT POINT(105, 100); POINT(115, 100)\n"},
		{name: "get_outside_viewport", vmSkip: vmNoOnError, want: "5", src: "ON ERROR GOTO H\nDIM A%(999)\nSCREEN 9\nVIEW (10,10)-(50,50)\nGET (0,0)-(60,20), A%\nPRINT \"wrong\"\nEND\nH: PRINT ERR\nEND\n"},
		{name: "more_errors", vmSkip: vmNoOnError, want: "75 75 68 5 3", src: "ON ERROR GOTO H\nOPEN \"F\" FOR OUTPUT AS #1: PRINT #1, \"abcd\": CLOSE\nOPEN \"F\" FOR RANDOM ACCESS READ AS #1 LEN = 4: PRINT #1, \"x\";: PUT #1, 1: CLOSE\n" +
			"OPEN \"COM1:9600\" FOR OUTPUT AS #1\nPRINT USING \"**\" + STRING$(23, \"#\"); 1\nSCREEN 9: VIEW (10,10)-(50,50), , 3: VIEW: PRINT POINT(9, 9)\nEND\nH: PRINT ERR;\nRESUME NEXT\n"},
		{name: "bounds_of_passed_arrays", vmSkip: "the VM passes no arrays to nested procedures", want: "3 0 4 2 2 ok", src: "DIM G(3, 4), H(1, 2, 3)\nCALL Show(G())\nCALL Two(H())\nX = RND(1)\nIF F(RND) < 1 THEN PRINT \"ok\"\nEND\n" +
			"SUB Show (M())\nPRINT Rows(M()); M(1, 4); UBOUND(M, 2);\nEND SUB\nFUNCTION Rows (M())\nRows = UBOUND(M, 1)\nEND FUNCTION\n" +
			"SUB Two (Z())\nD = 2\nPRINT UBOUND(Z, 2); UBOUND(Z, D);\nEND SUB\nSUB Unused (U())\nPRINT UBOUND(U, 1)\nUnused2 U()\nEND SUB\nSUB Unused2 (V())\nPRINT UBOUND(V, 2)\nEND SUB\n" +
			"FUNCTION F (X)\nF = X\nEND FUNCTION\n"},
	})
}
