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
		{name: "for_header_order", want: "1 5 9 1 2 3 1 2 3", vmSkip: "the VM has its own order", src: "FOR I = Rd TO Rd STEP Rd\nPRINT I;\nNEXT\nFOR I = Fu(1) TO Fu(2) STEP Fu(3)\nPRINT I; 2; 3;\nNEXT\n" +
			"DATA 1, 9, 4\nFUNCTION Rd\nREAD A\nRd = A\nEND FUNCTION\nFUNCTION Fu (X)\nPRINT X;\nFu = X\nEND FUNCTION\n"},
		{name: "for_header_errors", vmSkip: vmNoOnError, want: "1 E 11 F 6", src: "ON ERROR GOTO H\nFOR F = Fu(1) TO G \\ G\nNEXT\nPRINT \"F\";\nA = 40000\nFOR I% = A TO G \\ G\nNEXT\nEND\n" +
			"H: IF ERR = 11 THEN PRINT \"E\"; ERR; : RESUME NEXT\nPRINT ERR: END\nFUNCTION Fu (X)\nPRINT X;\nFu = X\nEND FUNCTION\n"},
		{name: "decr_lowest", vmSkip: vmNoOnError, want: "32769 2147483645 6 0", src: "ON ERROR GOTO H\nB% = -32768: A& = 1: DECR A&, B%: PRINT A&;\nDIM W&(5): W&(4) = -3: A& = -2147483647 - 1: DECR W&(4), A&: PRINT W&(4);\n" +
			"DECR C%, B%: PRINT C%\nEND\nH: PRINT ERR; : RESUME NEXT\n"},
		{name: "scalar_and_array_types", vmSkip: "the VM has no fixed strings", want: "ab   | 5 ab| 2 2 0 7", src: "TYPE T\nN AS STRING * 3\nEND TYPE\nDIM F AS INTEGER, F(3) AS STRING * 5\nF(1) = \"ab\": PRINT F(1); \"|\"; LEN(F(1));\n" +
			"DIM G AS STRING * 5, G(3) AS STRING * 2\nG(1) = \"abc\": PRINT G(1); \"|\"; LEN(G(1));\nDIM H AS STRING * 5, H(3) AS INTEGER\nH(1) = 2: PRINT H(1);\n" +
			"DIM A AS T, A(3) AS SINGLE\nA(1) = 4: ERASE A: PRINT A(1);\nDIM B(2) AS LONG\nS B()\nSUB S (A() AS LONG)\nDIM A AS LONG\nA = 7: A(1) = 1: PRINT A\nEND SUB\n"},
		{name: "handler_changes", vmSkip: vmNoOnError, want: "5", src: "DECLARE FUNCTION Fu (X)\nDIM SHARED Z\nON ERROR GOTO H\nPRINT (Z + 5) - Fu(1)\nEND\nH: Z = Z + 1: RESUME NEXT\nFUNCTION Fu (X)\nERROR 5\nEND FUNCTION\n"},
		{name: "long_of_float_operands", want: "16777214 16777219 9999999998 -341375006", src: "C! = 16777216: A# = -2.5\nPRINT C! - (NOT A#) - 1; C! + (3 MOD 12.5#);\nB! = 1E10: PRINT B! - (3 MOD 12.5#) + 1;\nPRINT -341375006\n"},
		{name: "mod_of_singles", vmSkip: vmNoSingle, want: "3.1 -7.9 same", src: "X = .1: Y = 7\nPRINT X + (Y MOD 4); X + (NOT Y);\nZ = X + (Y MOD 4)\nIF X + (Y MOD 4) = Z THEN PRINT \"same\"\n"},
		{name: "sgn_is_integer", vmSkip: vmNoSingle, want: "1.1 1.1 same", src: "X = .1: D# = 70000#: L& = 70000\nPRINT X + SGN(D#); X + SGN(L&);\nZ = X + SGN(D#)\nIF Z = X + SGN(D#) THEN PRINT \"same\"\n"},
		{name: "compare_singles", vmSkip: vmNoSingle, want: "1 2 3 4 5 6 7 8", src: "Z = 1 / 3: IF Z = 1 / 3 THEN PRINT 1;\nZ = SQR(2): IF Z = SQR(2) THEN PRINT 2;\nY = 7: Z = (Y MOD 4) / 7: IF Z = (Y MOD 4) / 7 THEN PRINT 3;\n" +
			"A% = 1: B% = 10: IF A% / B% = .1 THEN PRINT 4;\nD# = A% / 3: IF D# = A% / 3 THEN PRINT 5;\nZ = SIN(3): SELECT CASE Z\nCASE SIN(3): PRINT 6;\nEND SELECT\n" +
			"SELECT CASE SIN(3)\nCASE Z TO Z: PRINT 7;\nEND SELECT\nX = 0: WHILE X <> SQR(B%): X = SQR(B%): WEND: PRINT 8\n"},
		{name: "compare_large_constants", vmSkip: vmNoSingle, want: "1 2 3 4 5 6", src: "X = 2: IF SQR(X) < 1E38 * 10 THEN PRINT 1;\nIF 1E30 * 1E30 > SQR(5) THEN PRINT 2;\nIF 1 / 3 < 1E38 / .01 THEN PRINT 3;\n" +
			"SELECT CASE SQR(X)\nCASE IS < 1E38 * 10: PRINT 4;\nEND SELECT\nIF X < 1E38 * 10 THEN PRINT 5;\nSELECT CASE .1\nCASE IS < 1E38 * 10: PRINT 6\nEND SELECT\n"},
		{name: "signed_large_constants", vmSkip: vmNoSingle, want: "7 8 9", src: "IF 3 < -(1E38 * -10) THEN PRINT 7;\nSELECT CASE 1E38 * -10\nCASE IS < 5: PRINT 8;\nEND SELECT\nX = 2: IF -10 * 1E38 < X THEN PRINT 9\n"},
		{name: "single_constants", vmSkip: vmNoSingle, want: "-1 .3333333 -1 -1 ok ok ok ok as IF long", src: "CONST C = 1 / 3, U = 2 ^ .5\nZ = 1 / 3: PRINT Z = C; C;\nA = U: PRINT A = U;\nZ = C * 2: PRINT Z = C * 2;\n" +
			"X = .1: Z = 1 / 3\nSELECT CASE .1\nCASE X: PRINT \"ok \";\nEND SELECT\nSELECT CASE 1 / 3\nCASE Z: PRINT \"ok \";\nEND SELECT\nSELECT CASE -.1\nCASE -X: PRINT \"ok \";\nEND SELECT\n" +
			"D# = .1#: SELECT CASE .1#\nCASE D#: PRINT \"ok \";\nEND SELECT\nSELECT CASE .1\nCASE D#: PRINT \"as IF \";\nEND SELECT\nL& = 100001: SELECT CASE 100001\nCASE L&: PRINT \"long\"\nEND SELECT\n"},
		{name: "err_is_integer", vmSkip: vmNoOnError, want: "5.1 .1", src: "X = .1: ON ERROR GOTO H: ERROR 5\nPRINT X + PEEK(0) * 0\nEND\nH: PRINT X + ERR;: RESUME NEXT\n"},
		{name: "using_single", vmSkip: vmNoSingle, want: "0.3333333433 1.7320507765 0.3333333333", src: "C% = 1: D% = 3: B = 3: X# = 1: PRINT USING \"#.##########\"; C% / D%;: PRINT \" \";: PRINT USING \"#.##########\"; SQR(B);: PRINT \" \";: PRINT USING \"#.##########\"; X# / 3\n"},
		{name: "open_mode_expression", vmSkip: "the VM has no OPEN with a variable mode", want: "HI 4 54 54 HI", src: "M$ = \"O\": OPEN M$, 1, \"Z\": PRINT #1, \"HI\": CLOSE 1: N$ = \"input\": OPEN N$, #1, \"Z\": LINE INPUT #1, A$: PRINT A$;: CLOSE 1\n" +
			"OPEN LEFT$(\"APP\", 1), 1, \"Z\": PRINT LOF(1);: CLOSE 1: ON ERROR GOTO H\nX$ = \"X\": OPEN X$, 1, \"Z\"\nX$ = \"\": OPEN X$, 1, \"Z\"\nOPEN \"Input\", 1, \"Z\": LINE INPUT #1, A$: PRINT A$\nEND\nH: PRINT ERR;: RESUME NEXT\n"},
		{name: "field_after_close", vmSkip: "the VM has no FIELD", want: "[BOB] later", src: "DIM B$(2)\nOPEN \"R\", #1, \"Z\", 10\nFIELD #1, 10 AS N$: LSET N$ = \"BOB\": PUT #1, 1: GET #1, 1\nN$ = RTRIM$(N$): CLOSE #1: PRINT \"[\"; N$; \"] \";\n" +
			"OPEN \"R\", #1, \"Z\", 10: FIELD #1, 10 AS B$(1): B$(1) = \"later\": RESET: PRINT B$(1)\n"},
		{name: "own_stick_function", vmSkip: "the VM has no procedures of its own with these names", want: "6 5 7", src: "DEFINT A-Z\nDIM PEN%(3): PEN%(1) = 5\nPRINT STICK(3); PEN(1);\nDIM STRIG(3) AS SINGLE: STRIG!(1) = 7: PRINT STRIG(1)\nFUNCTION STICK%(X)\nSTICK% = X * 2\nEND FUNCTION\n"},
		{name: "no_joystick", want: "0 0 0 0", src: "OPTION BASE 1\nDEFSTR S\nX# = STICK(0)\nPRINT X#; STICK(11); STRIG(0); PEN(1)\n"},
		{name: "own_stick", want: "5", src: "DIM STICK(3)\nSTICK(2) = 5: PRINT STICK(2)\n"},
		{name: "field_same_variable", vmSkip: "the VM has no FIELD", want: "0 xyz|xyz", src: "OPEN \"Z\" FOR RANDOM AS #1 LEN = 6\nFIELD #1, 3 AS A$, 3 AS A$\nLSET A$ = \"xyz\"\nFIELD #1, 6 AS B$\nPRINT ASC(B$); MID$(B$, 4); \"|\"; A$\n"},
		{name: "field_width_0", vmSkip: "the VM has no FIELD", want: "[][]", src: "H$ = \"Ab\": G$ = \"x\"\nOPEN \"Z\" FOR RANDOM AS #1 LEN = 7\nFIELD #1, 0 AS G$, 7 AS A$, 0 AS H$\nPRINT \"[\"; H$; \"][\"; G$; \"]\"\n"},
		{name: "double_literals", vmSkip: "the VM has other number types", want: ".7000000000000001 same .7999999999999999 1 3", src: "X# = .1#: PRINT 7 * .1#;\nIF 7 * .1# = 7 * X# THEN PRINT \"same\"; ELSE PRINT \"different\";\nPRINT .1# + .7#; .5# * 2; \nA% = .5# * 6: PRINT A%\n"},
		{name: "generated_names", vmSkip: vmNoOnError, want: "1 2 3", src: "ON ERROR GOTO H\nfunc = 1: b_func = 2: PRINT func; b_func;\nstart_1 = 5\nFOR I = 1 TO 4 \\ start_1 + 2\nstart_1 = start_1 + 1\nNEXT\nPRINT I\nEND\nH: RESUME NEXT\n"},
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
		{name: "old_spellings", want: "x y yes else 15 255 5 9 1 2 a", src: "IF 1 THEN PRINT \"x \";:PRINT \"y \";\nA = 6: IF A = 6, THEN PRINT \"yes \";\nIF A = 5, THEN\nELSEIF A = 7, THEN\nELSE\nPRINT \"else\";\nEND IF\n" +
			"PRINT &17; &377;\nDIM B(1 TO 2, 5 TO 9)\nPRINT LBOUND(B(2)); UBOUND(B(2)); LBOUND(B(1)); UBOUND(B(1));\nREAD Q$\nPRINT \" \"; Q$; \"\nDATA \"a\n"},
		{name: "beep_count", vmSkip: "the VM has no sound", want: "ok", src: "BEEP 2: BEEP: PRINT \"ok\"\n"},
		{name: "own_names_suffix", vmSkip: "the VM has no procedures of its own with these names", want: "77 77 <a> <a>", src: "DEFSTR S-T\nPRINT CEIL(2.5); CEIL!(2.5); \" \"; TRIM$(\"a\"); \" \"; TRIM(\"a\")\nEND\n" +
			"FUNCTION CEIL! (X)\nCEIL! = 77\nEND FUNCTION\nFUNCTION TRIM (S)\nTRIM = \"<\" + S + \">\"\nEND FUNCTION\n"},
		{name: "locate_and_lock", vmSkip: vmNoOnError, want: " 5  5 ok-1.402847", src: "ON ERROR GOTO H\nLOCATE , , 0: LOCATE , , 1\nLOCATE , , 2\nOPEN \"F\" FOR RANDOM AS #1 LEN = 4\nLOCK 1: UNLOCK 1: LOCK 1, 2: UNLOCK 1, 2\nLOCATE , , -1\nPRINT \"ok\";\n" +
			"SCREEN 2: WINDOW (-4,-3)-(4,3): PSET (-1.402847, 0): PRINT POINT(2)\nEND\nH: PRINT ERR;\nRESUME NEXT\n"},
		{name: "play_errors", vmSkip: vmNoOnError, want: "5 5 5 5 5 5 5 5 5 5 5 5 5 ok", src: "ON ERROR GOTO H\nPLAY \"Q\": PLAY \"O9\": PLAY \"L65C\": PLAY \"T300\": PLAY \"N85\": PLAY \"MX\": PLAY \"XA$;\": PLAY \"M\": PLAY \"O\": PLAY \"P\": PLAY \"C65\": PLAY \"P0.\": PLAY \"C##\"\n" +
			"PLAY \"t 255; l 6 4 o 3 c # 64 e-64 p0 n 0 > < mb ms\"\nPRINT \"ok\"\nEND\nH: PRINT ERR;\nRESUME NEXT\n"},
		{name: "using_16_digits", want: "99999999999999.9800|9876543210.98765400|123456789012345.700|%100000000000000000000.000|0.00000000000000012346| 1200.E-02|", src: "PRINT USING \"##############.####|\"; 99999999999999.99#;\nPRINT USING \"##########.########|\"; 9876543210.987654#;\nPRINT USING \"###############.###|\"; 123456789012345.67#;\n" +
			"PRINT USING \"#.###|\"; 1D20;\nPRINT USING \"#.####################|\"; 1.2345678D-16;\nPRINT USING \"####,.^^^^|\"; 12\n"},
		{name: "using_mismatch", vmSkip: vmNoOnError, want: "1.5  13", src: "ON ERROR GOTO H\nPRINT USING \"##.# &\"; 1.5; 7\nEND\nH: PRINT ERR\nRESUME NEXT\n"},
		{name: "data_items", vmSkip: vmNoOnError, want: "0  5 1D400 -1D400  5  6  2  2  7", src: "ON ERROR GOTO H\nDATA\nDATA 5\nREAD A, B: PRINT A; B;\nDATA 1D400, -1D400, \" 5\", 1D400, \"5\", \"\", 7\nREAD A$, B$, C$: PRINT A$; \" \"; B$; C$; \" \";\n" +
			"READ A\nREAD C$: READ A\nREAD C$: READ A\nREAD C$: READ A: PRINT A\nEND\nH: PRINT ERR;\nRESUME NEXT\n"},
		{name: "ranges", vmSkip: vmNoOnError, want: "6 6 6 6 5 5 5 ok", src: "ON ERROR GOTO H\nA# = NOT 5000000000#\nA# = 3000000000 OR 1\nA# = 1E10 AND 1\nA$ = CHR$(40000)\nSCREEN 1: LOCATE 5, 41\nCIRCLE (100, 100), -.4\nWINDOW (0,0)-(3200,2000): CIRCLE (100, 100), -4\nPRINT E$; \" ok\"\nEND\nH: E$ = E$ + STR$(ERR)\nRESUME NEXT\n"},
		{name: "data_numbers", want: "6  255  1500 +8 15 15 &H1F", src: "READ A, B, C, A$, D, E, B$\nPRINT A; B; C; A$; D; E; B$\nDATA +6, &HFF, +1.5E+3, +8, &O17, &17, &H1F\n"},
		{name: "round5_errors", vmSkip: vmNoOnError, want: "6 6 2 5 5 5 5 5 *150.00E-02", src: "ON ERROR GOTO H\nA$ = CHR$(-40000)\nA$ = CHR$(40000)\nREAD A\nDATA \"+6\"\nPLAY \"E#\": PLAY \"b+\": PLAY \"C-\": PLAY \"F-\": BEEP -1\nPLAY \"T255L64MLC0C#D-E-F#G-A#B-\"\n" +
			"PRINT USING \"**##.##^^^^\"; 1.5\nEND\nH: PRINT ERR;\nRESUME NEXT\n"},
		{name: "drawing_in_text_mode", vmSkip: vmNoOnError, want: "5 5 5 5 5 5 5 5 5 5 1,2,3 255", src: "DIM S%(20)\nON ERROR GOTO H\nPSET (1,1)\nLINE (0,0)-(5,5)\nA = POINT(1,1)\nCIRCLE (9,9), 3\nPAINT (1,1)\nDRAW \"R5\"\nVIEW (1,1)-(9,9)\nWINDOW (1,1)-(9,9)\nGET (0,0)-(3,3), S%\nPUT (0,0), S%\n" +
			"VIEW: WINDOW\nSCREEN 3: PSET (1,1)\nWRITE 1; 2, 3\nREAD A: PRINT A\nDATA &HFF&\nEND\nH: PRINT ERR;\nRESUME NEXT\n"},
		{name: "bounds_of_other_array", vmSkip: "the VM is only for tests", want: "5 -2 0 1 5 6 -2 1", src: "REDIM A%(-1 TO 1)\nREDIM A%(-2 TO 1)\nA%(-2) = 5: A%(1) = 6\nQ\nP\nPRINT A%(-2); A%(1); LBOUND(A%); UBOUND(A%)\nSUB Q\nSHARED A%()\nPRINT A%(-2); LBOUND(A%)\nEND SUB\nSUB P\nREDIM A%(2)\nA%(2) = 1\nREDIM A%(1 TO 2)\nPRINT A%(2); LBOUND(A%)\nEND SUB\n"},
		{name: "erase_static_with_other_array", vmSkip: "the VM is only for tests", want: "5 0", src: "DIM I%(2)\nI%(1) = 5\nQ\nERASE I%\nPRINT I%(1)\nCALL P\nSUB Q\nSHARED I%()\nPRINT I%(1)\nEND SUB\nSUB P\nREDIM I%(1 TO 4)\nEND SUB\n"},
		{name: "fixed_array_lset", vmSkip: "the VM is only for tests", want: "[he][x ]", src: "DIM SHARED A(3) AS STRING * 2\nLSET A(1) = \"x\"\nS\nPRINT \"[\"; A(2); \"][\"; A(1); \"]\"\nSUB S\nA(2) = \"hello\"\nEND SUB\n"},
		{name: "fixed_array_and_parameter", vmSkip: "the VM is only for tests", want: "[ ][ab] 5", src: "DIM SHARED NAM(3) AS STRING * 2\nE1\nPRINT \"[\"; NAM(1); \"][\"; NAM(2); \"]\"\nOTHER 5\nSUB E1\nNAM(1) = \"abc\"\nERASE NAM\nNAM(2) = \"abc\"\nEND SUB\nSUB OTHER (NAM AS INTEGER)\nPRINT NAM\nEND SUB\n"},
		{name: "def_fn_erase", vmSkip: "the VM is only for tests", want: "ok[]", src: "DIM A$(3)\nA$(1) = \"x\"\nDEF FNa$ (N%)\nERASE A$\nFNa$ = \"ok\"\nEND DEF\nPRINT FNa$(1); \"[\"; A$(1); \"]\"\n"},
		{name: "def_fn_erase_records", vmSkip: "the VM is only for tests", want: "1 0", src: "TYPE T\n X AS INTEGER\n S AS STRING * 2\nEND TYPE\nDIM V(2) AS T\nDEF FNe% (N%)\n  ERASE V\n  FNe% = N%\nEND DEF\nV(1).X = 3\nPRINT FNe%(1); V(1).X\n"},
		{name: "def_fn_redim", vmSkip: "the VM is only for tests", want: "7 0 2 0", src: "REDIM A%(1 TO 2)\nDEF FNa% (N%)\n  REDIM A%(0 TO 2)\n  FNa% = 7\nEND DEF\nPRINT FNa%(1); LBOUND(A%); UBOUND(A%); A%(0)\n"},
		{name: "shared_scalar_own_array", vmSkip: "the VM is only for tests", want: "5 7", src: "A = 5\nDIM A(2)\nP\nSUB P\nSHARED A\nDIM A(3)\nA(3) = 7: PRINT A; A(3)\nEND SUB\n"},
		{name: "def_fn_parameter_swap", vmSkip: "the VM is only for tests", want: "3 main", src: "DIM X AS STRING * 4, A AS INTEGER\nX = \"main\": A = 5\nDEF FNq% (X)\n  SWAP X, B\n  FNq% = B\nEND DEF\nPRINT FNq%(3); X\n"},
		{name: "def_fn_parameter_string", vmSkip: "the VM is only for tests", want: "4 mainabc!", src: "DIM V1 AS STRING\nV1 = \"main\"\nDEF FNq% (V1$)\n  T$ = V1$ + \"!\"\n  FNq% = LEN(T$)\nEND DEF\nPRINT FNq%(\"abc\"); V1; T$\n"},
		{name: "index_before_function", vmSkip: "the VM is only for tests", want: "9 0 10 0", src: "DIM A%(3)\nB% = 1\nA%(B%) = K%(B%)\nPRINT A%(1); A%(2)\nB% = 1\nA%(ABS(B%)) = K%(B%) + 1\nPRINT A%(1); A%(2)\nFUNCTION K% (X%)\nX% = X% + 1\nK% = 9\nEND FUNCTION\n"},
		{name: "redim_under_shared_name", vmSkip: "the VM is only for tests", want: "9 7 9 7", src: "REDIM SHARED A%(2)\nA%(1) = 5\nS A%()\nSUB S (P%())\nREDIM A%(9)\nA%(1) = 7\nPRINT UBOUND(P%); P%(1); UBOUND(A%); A%(1)\nEND SUB\n"},
		{name: "static_scalar_shared_array", vmSkip: "the VM is only for tests", want: "5 5", src: "DIM SHARED N AS INTEGER\nDIM A(2) AS INTEGER\nN = 1: A(1) = 5\nP\nPRINT A(1)\nSUB P\nSHARED A() AS INTEGER\nSTATIC A2, A\nPRINT A(1)\nEND SUB\n"},
		{name: "element_argument_before_function", vmSkip: "the VM is only for tests", want: "7 2 9 1", src: "DIM V%(3)\nV%(1) = 7: V%(2) = 8: V%(3) = 9\nJ% = 1\nCALL P(V%(J%), F%(J%))\nJ% = 1\nSWAP V%(J%), V%(F%(J%) + 1)\nPRINT V%(1); V%(3) - 6\n" +
			"SUB P (A%, B%)\nPRINT A%; B%;\nEND SUB\nFUNCTION F% (X%)\nX% = X% + 1\nF% = X%\nEND FUNCTION\n"},
		{name: "redim_two_levels", vmSkip: "the VM is only for tests", want: "9 42 9 42", src: "REDIM SHARED A%(5)\nA%(1) = 1\nCALL P(A%())\nSUB P (B%())\nCALL Q(B%())\nPRINT UBOUND(B%); B%(1)\nEND SUB\nSUB Q (C%())\nREDIM A%(9)\nA%(1) = 42\nPRINT UBOUND(C%); C%(1);\nEND SUB\n"},
		{name: "redim_dynamic_dim", vmSkip: "the VM is only for tests", want: "9 42", src: "'$DYNAMIC\nDIM A%(5)\nA%(1) = 1\nCALL P(A%())\nSUB P (B%())\nSHARED A%()\nREDIM A%(9)\nA%(1) = 42\nPRINT UBOUND(B%); B%(1)\nEND SUB\n"},
		{name: "order_of_side_effects", vmSkip: "the VM is only for tests", want: "7 0 2 0 aZcabc 2 0 1 2 21,2,2 2 2 0", src: "TYPE R\nN AS INTEGER\nEND TYPE\nDIM A(3, 3), B(3, 3), Q(3) AS R, S$(3)\nK = 1: A(K, H%(K)) = 7: PRINT A(1, 2); A(2, 2);\nX = 1: Q(X).N = H%(X): PRINT Q(1).N; Q(2).N;\nX = 1: S$(1) = \"abc\": S$(2) = \"abc\": MID$(S$(X), H%(X), 1) = \"Z\": PRINT S$(1); S$(2);\nX = 1: INCR B(X, 1), H%(X): PRINT B(1, 1); B(2, 1);\nX = 1: PRINT USING \"## ## ##\"; X; H%(X); X;\nX = 1: WRITE X, H%(X), X\nX = 2: N = 0: FOR I = X TO H%(X): N = N + 1: NEXT: PRINT N;\nX = 1: SCREEN 1: PSET (X, H%(X)), 2: PRINT POINT(1, 2); POINT(2, 2)\nFUNCTION H% (V)\nV = V + 1\nH% = V\nEND FUNCTION\n"},
		{name: "equal_products", vmSkip: "the VM is only for tests", want: " 0  0  0  0", src: "A# = .1: B# = .3: PRINT A# * A# - A# * A#; A# * B# - B# * A#;\nB = 2.2: A = 1.1: C = 1.1: PRINT SQR(B * B - 4 * A * C);\nFOR I = 1 TO 20: Y = I / 7: N = N + ABS(SGN(Y * Y - Y * Y)): NEXT: PRINT N\n"},
		{name: "long_and_single", vmSkip: "the VM is only for tests", want: " 123456789  123456789  123456790  2147483647", src: "L& = 123456789: H! = .5: ONE! = 1\nX& = L& * ONE!: PRINT X&;\nX& = L& + .25: PRINT X&;\nX& = L& + H!: PRINT X&;\nIF L& = 123456791 * ONE! THEN PRINT \"bad\";\nM& = 2147483647: X& = M& * ONE!: PRINT X&\n"},
		{name: "long_results", vmSkip: "the VM is only for tests", want: " 123456789  123456789  30864197.25  123456789\n 25769803767", src: "L& = 123456789\nPRINT ABS(L& \\ 1); INT(L& AND L&); (L& \\ 1) / 4; FIX(L& MOD 200000000)\nA& = 3: PRINT 2147483647 * 4 * (3 OR 1) + A&\n"},
		{name: "bits_out_of_range", vmSkip: "the VM is only for tests", want: " 6  0\n 6  0\n 6 \n 2147483647", src: "ON ERROR GOTO H\nC& = 2147483647: X# = 5 * C& XOR 5: PRINT X#\nL& = -2147483648&: X# = -L& AND -1: PRINT X#\nPRINT NOT -L&: PRINT C& AND -1\nEND\nH: PRINT ERR;: RESUME NEXT\n"},
		{name: "dynamic_comment", vmSkip: "the VM is only for tests", want: " 0  9", src: "'$DYNAMIC\nDIM A(3)\nREM $STATIC\nDIM B(3): B(1) = 5\nERASE A: ERASE B\nPRINT B(1);\nON ERROR GOTO H\nPRINT A(1)\nEND\nH: PRINT ERR: END\n"},
		{name: "bounds_with_calls", vmSkip: "the VM is only for tests", want: " 4  4  1  2  2  3  0", src: "N = 5\nREDIM A(2, F(N))\nPRINT UBOUND(A, 2); N;\nA(2, 4) = 1\nX = 1: REDIM D(X TO H(X), X TO H(X))\nPRINT LBOUND(D, 1); UBOUND(D, 1); LBOUND(D, 2); UBOUND(D, 2);\nDIM R(9, RND * 90 + 5): S = 0: FOR I = 0 TO 9: S = S + R(I, UBOUND(R, 2)): NEXT: PRINT S\nFUNCTION F (V)\nV = V - 1\nF = V\nEND FUNCTION\nFUNCTION H (V)\nV = V + 1\nH = V\nEND FUNCTION\n"},
		{name: "redim_of_parameter", vmSkip: "the VM is only for tests", want: " 9  9  9  12  12  7", src: "REDIM SHARED A%(5)\nCALL P(A%(), A%())\nREDIM A%(5)\nCALL P2(A%())\nSUB P (B%(), C%())\nREDIM B%(9)\nPRINT UBOUND(B%); UBOUND(C%); UBOUND(A%);\nEND SUB\nSUB P2 (B%())\nCALL R(A%())\nB%(1) = 7\nPRINT UBOUND(B%); UBOUND(A%); A%(1)\nEND SUB\nSUB R (C%())\nREDIM C%(12)\nEND SUB\n"},
		{name: "value_arguments", vmSkip: "the VM is only for tests", want: " 1  2  12 aax", src: "X = 1: CALL P((X), F(X))\nX = 1: PRINT G((X), F(X));\nS$ = \"a\": PRINT J$((S$), K$(S$))\nSUB P (A, B)\nPRINT A; B;\nEND SUB\nFUNCTION G (A, B)\nG = A * 10 + B\nEND FUNCTION\nFUNCTION F (V)\nV = V + 1\nF = V\nEND FUNCTION\nFUNCTION J$ (A$, B$)\nJ$ = A$ + B$\nEND FUNCTION\nFUNCTION K$ (V$)\nV$ = V$ + \"x\"\nK$ = V$\nEND FUNCTION\n"},
		{name: "file_number_once", vmSkip: "the VM is only for tests", want: " 5  6  1\n 5  6", src: "A$ = \"n\"\nOPEN A$ FOR OUTPUT AS #LEN(F$(A$)): PRINT #2, 5: PRINT #2, 6: CLOSE\nOPEN \"n\" FOR INPUT AS #1: N = 0: INPUT #G(N), A, B: PRINT A; B; N: CLOSE\nOPEN \"n\" FOR INPUT AS #1: N = 1: INPUT #N, N, A: PRINT N; A: CLOSE : KILL \"n\"\nFUNCTION F$ (Q$)\nQ$ = Q$ + \"x\"\nF$ = Q$\nEND FUNCTION\nFUNCTION G (Q)\nQ = Q + 1\nG = Q\nEND FUNCTION\n"},
		{name: "long_results_with_single", vmSkip: "the VM is only for tests", want: " 123456789  123456789.5  123456789 eq\n 16777218", src: "D# = 123456789: S! = 1: H! = .5\nY& = (D# \\ 1) * S!: PRINT Y&; (D# AND -1) + H!; (D# \\ 1) / S!;\nIF (D# \\ 1) * S! = 123456789 THEN PRINT \"eq\"\nL& = 16777217: INCR S!, L&: PRINT CDBL(S!)\n"},
	})
}
