package integration

import (
	"strings"
	"testing"
)

// TestBehaviourOutfix covers the faults in input and output of go-basic-3k2.69.
func TestBehaviourOutfix(t *testing.T) {
	// trap prints the number of the error of the statements before it.
	const trap = "PRINT \"none\"\nEND\nH:\nPRINT \"err\"; ERR\nEND\n"

	runBehaviour(t, []behaviourCase{
		// 1: the shortest digits
		{name: "money", exact: true, want: " .07  8.03  .56 \n .94  .07\n.07,8.03\n", src: `A# = .07: B# = 8.03: PRINT A#; B#; .56#
D# = 94: PRINT D# / 100; STR$(A#)
WRITE A#, B#
`},
		{name: "single_digits", exact: true, want: " .000986 \n", src: "A! = .000986\nPRINT A!\n"},
		{name: "third", exact: true, want: " .3333333333333333 \n", src: "A# = 1\nPRINT A# / 3\n"},

		// 2: comments in code page 437
		{name: "comment_bytes", exact: true, want: "ok\n",
			src: "REM \xc9\xcd\xbb box\n' \xba \xba\nPRINT \"ok\" ' \xff\n"},

		// 5: PRINT USING with the wrong type or without a field
		{name: "using_string_for_number", want: "err 13", vmSkip: vmNoOnError,
			src: "ON ERROR GOTO H\nPRINT USING \"##.##\"; \"abc\"\n" + trap},
		{name: "using_number_for_string", want: "err 13", vmSkip: vmNoOnError,
			src: "ON ERROR GOTO H\nPRINT USING \"&\"; 5\n" + trap},
		{name: "using_no_field", want: "err 5", vmSkip: vmNoOnError,
			src: "ON ERROR GOTO H\nPRINT USING \"abc\"; 5\n" + trap},

		// 6: INPUT ; keeps the cursor on the line
		{name: "input_stay", exact: true, stdin: "5\nxy\n", want: "n?  5 l:xy\n", src: `INPUT ; "n"; A
PRINT A;
LINE INPUT ; "l:"; B$
PRINT B$
`},
		{name: "input_stay_column", exact: true, stdin: "abc\nabc\n", want: "n?  7 \nn?  1 \n", src: `INPUT ; "n"; A$
PRINT POS(0)
INPUT "n"; A$
PRINT POS(0)
`},
		{name: "input_stay_no_prompt", exact: true, stdin: "4,5\n", want: "?  9 \n", src: "INPUT ; A, B\nPRINT A + B\n"},

		// 7: INPUT$, POS and CSRLIN
		{name: "inputs_keyboard", exact: true, stdin: "abcde\nrest\n", want: "[ab][cde]\n? rest\n", src: `A$ = INPUT$(2)
B$ = INPUT$(3)
PRINT "["; A$; "]["; B$; "]"
C$ = INPUT$(1)
INPUT D$
PRINT D$
`},
		{name: "inputs_file", exact: true, want: "[ab][c\r\n]-1 \n", src: `OPEN "T.TXT" FOR OUTPUT AS #1
PRINT #1, "abc"
CLOSE #1
OPEN "T.TXT" FOR INPUT AS #1
A$ = INPUT$(2, #1)
B$ = INPUT$(3, 1)
PRINT "["; A$; "]["; B$; "]"; EOF(1)
`},
		{name: "inputs_end_of_file", want: "err 62", vmSkip: vmNoOnError, src: `ON ERROR GOTO H
OPEN "T.TXT" FOR OUTPUT AS #1
PRINT #1, "abc"
CLOSE #1
OPEN "T.TXT" FOR INPUT AS #1
A$ = INPUT$(9, #1)
` + trap},
		{name: "inputs_end_of_stdin", stdin: "a", want: "err 62", vmSkip: vmNoOnError,
			src: "ON ERROR GOTO H\nA$ = INPUT$(2)\n" + trap},
		{name: "pos_csrlin", exact: true, want: "abc 4 \n 2 \n", src: "PRINT \"abc\"; POS(0)\nPRINT CSRLIN\n"},
		{name: "csrlin_after_locate", want: "\x1b[7;3H \x1b[2J\x1b[H 7 8", vmSkip: vmNoScreen,
			src: "LOCATE 7, 3\nR = CSRLIN\nPRINT\nS = CSRLIN\nCLS\nPRINT R; S\n"},

		// 8: the width of the screen
		{name: "tab_after_width", exact: true, want: "    y\n", src: "PRINT TAB(85); \"y\"\n"},
		{name: "sixth_zone", exact: true, src: "PRINT 1, 2, 3, 4, 5, 6\n",
			want: " 1             2             3             4             5 \n 6 \n"},
		{name: "wrapped_column", exact: true, want: strings.Repeat("x", 83) + "  y\n",
			src: "PRINT STRING$(83, \"x\"); TAB(6); \"y\"\n"},
		{name: "file_has_no_width", exact: true, want: " 85  71 \n", src: `OPEN "T.TXT" FOR OUTPUT AS #1
PRINT #1, TAB(85); "y"
PRINT #1, 1, 2, 3, 4, 5, 6
CLOSE #1
OPEN "T.TXT" FOR INPUT AS #1
LINE INPUT #1, A$
LINE INPUT #1, B$
PRINT LEN(A$); INSTR(B$, "6") - 1
`},

		// 9: five carets
		{name: "five_carets", exact: true, want: " 2.35E+002\n 2.35E+02\n",
			src: "PRINT USING \"##.##^^^^^\"; 234.56\nPRINT USING \"##.##^^^^\"; 234.56\n"},

		// 10: quotes and numbers of INPUT
		{name: "input_quote_inside", exact: true, stdin: "5\" pipe,3\n", want: "? 5\" pipe 3 \n",
			src: "INPUT A$, B\nPRINT A$; B\n"},
		{name: "input_text_after_quote", exact: true, stdin: "\"abc\"x,1\n\"a,c\",2\n",
			want: "? ?Redo from start\n? a,c 2 \n", src: "INPUT A$, B\nPRINT A$; B\n"},
		{name: "input_bad_hex", exact: true, stdin: "&xyz\n&H1F\n",
			want: "? ?Redo from start\n?  31 \n", src: "INPUT A\nPRINT A\n"},

		// 11: STRING$ with a code that no character has
		{name: "string_code_256", want: "err 5", vmSkip: vmNoOnError,
			src: "ON ERROR GOTO H\nA$ = STRING$(3, 256)\n" + trap},
		{name: "string_code_variable", want: "err 5", vmSkip: vmNoOnError,
			src: "ON ERROR GOTO H\nN = 300\nA$ = STRING$(3, N)\n" + trap},

		// 12: a blinking colour is the colour minus 16
		{name: "color_blink", exact: true, vmSkip: vmNoScreen, src: "COLOR 20\nPRINT \"x\"\nCOLOR 4\nPRINT \"x\"\n",
			want: "\x1b[31mx\n\x1b[31mx\n"},

		// 13: DELAY is a name and a statement
		{name: "delay_name", want: "3 1 2 6", src: `DELAY = 3
PRINT DELAY;
FOR DELAY = 1 TO 2
PRINT DELAY;
NEXT DELAY
DELAY 0
DELAY .001
PRINT DELAY * 2
`},

		// 14: the operators of constant expressions
		{name: "meta_operators", want: "a b c", src: `%N = 7 \ 2
%M = 7 MOD 4
%X = 5 XOR 1
$IF %N = 3
PRINT "a ";
$ENDIF
$IF %M = 3
PRINT "b ";
$ENDIF
$IF %X = 4
PRINT "c"
$ENDIF
`},

		// 15: STRING * n
		{name: "fixed_let", exact: true, want: "[     ][abcde][ab   ] 5 \n", src: `DIM S AS STRING * 5
PRINT "["; S; "]";
S = "abcdefgh"
PRINT "["; S; "]";
S = "ab"
PRINT "["; S; "]"; LEN(S)
`},
		{name: "fixed_const_length", exact: true, want: "[ab  ]\n", src: `CONST N = 4
DIM S AS STRING * N
S = "ab"
PRINT "["; S; "]"
`},
		{name: "fixed_input_read", exact: true, stdin: "abcdef\nx\n", want: "? [abc][x  ][q  ]\n", src: `DIM S AS STRING * 3, T AS STRING * 3, U AS STRING * 3
INPUT S
LINE INPUT T
READ U
PRINT "["; S; "]["; T; "]["; U; "]"
DATA q
`},
		{name: "fixed_array", exact: true, stdin: "z\n", want: "[   ][abc][x  ]\n? [z  ]\n", src: `DIM A(3) AS STRING * 3
A(1) = "abcdef"
READ A(2)
PRINT "["; A(0); "]["; A(1); "]["; A(2); "]"
INPUT A(3)
PRINT "["; A(3); "]"
DATA x
`},
		{name: "fixed_shared", exact: true, want: "[abc][q  ]\n", src: `DIM SHARED S AS STRING * 3
DIM SHARED A(1) AS STRING * 3
CALL P
PRINT "["; S; "]["; A(1); "]"
SUB P
S = "abcdef"
A(1) = "q"
END SUB
`},
		{name: "fixed_argument", exact: true, want: "[ab ][lon]\n", src: `DIM S AS STRING * 3
S = "ab"
CALL P(S)
PRINT "["; S; "]"
SUB P (X$)
PRINT "["; X$; "]";
X$ = "longer"
END SUB
`},
		{name: "fixed_local", exact: true, want: "[   ][abc][   ][abc]\n", src: `CALL P
CALL P
PRINT
SUB P
DIM S AS STRING * 3
PRINT "["; S; "]";
S = "abcdef"
PRINT "["; S; "]";
END SUB
`},
		{name: "fixed_swap", exact: true, want: "[lon][ab ]\n", src: `DIM S AS STRING * 3
S = "ab"
T$ = "longer"
SWAP S, T$
PRINT "["; S; "]["; T$; "]"
`},
		{name: "fixed_erase", exact: true, want: "[   ]\n",
			vmSkip: "the VM removes a static array at ERASE: see TestBehaviourEraseClear", src: `DIM A(2) AS STRING * 3
A(1) = "abc"
ERASE A
PRINT "["; A(1); "]"
`},
		{name: "fixed_clear", exact: true, want: "[   ][   ]\n", src: `DIM S AS STRING * 3, A(2) AS STRING * 3
S = "abc"
A(1) = "abc"
CLEAR
PRINT "["; S; "]["; A(1); "]"
`},

		// 16: USING after other items
		{name: "using_after_item", exact: true, want: "x 2.5\na  1.0  2.0 end\n",
			src: "PRINT \"x\"; USING \"##.#\"; 2.5\nPRINT \"a \"; USING \"##.# \"; 1, 2;\nPRINT \"end\"\n"},
	})
}
