package integration

import "testing"

const printRules = `PRINT "A";"B";"C"
PRINT 1;-2;3
A = 1000000
PRINT A
PRINT 1,2
PRINT "A"; TAB(10); "B"
PRINT "x";
PRINT "y"
S = 0.1
PRINT STR$(S)
`

const printRulesWant = "ABC\n 1 -2  3 \n 1000000 \n 1             2 \nA        B\nxy\n .1\n"

// showFile prints t.txt between brackets, line by line.
const showFile = `CLOSE #1
OPEN "t.txt" FOR INPUT AS #1
WHILE NOT EOF(1)
LINE INPUT #1, L$
PRINT "["; L$; "]"
WEND
`

const openOut = "OPEN \"t.txt\" FOR OUTPUT AS #1\n"

var printCases = []behaviourCase{
	{name: "print_rules", exact: true, src: printRules, want: printRulesWant},
	{name: "print_double", exact: true, src: "B# = 123456789\nPRINT B#\n", want: " 123456789 \n"},
	{name: "print_zone_state", exact: true, src: "PRINT \"A\",\nPRINT \"B\"\n", want: "A             B\n"},
	{name: "print_int", exact: true, src: "A% = 5\nPRINT A%\n", want: " 5 \n"},
	{name: "print_zones", exact: true, src: "PRINT 1,2,3\nPRINT ,\"x\"\nPRINT 1,,2\n",
		want: " 1             2             3 \n              x\n 1                           2 \n"},
	{name: "print_tab_spc", exact: true, src: "N = 5\nPRINT \"ABCDEF\"; TAB(N); \"x\"; SPC(2); \"y\"\nPRINT TAB(3); 7\n",
		want: "ABCDEF\n    x  y\n   7 \n"},
	{name: "print_literals", exact: true, src: "PRINT .1; 1.5; 1E7; -.25; 5 / 2; 3#\n", want: " .1  1.5  1E+07 -.25  2.5  3 \n"},
	{name: "print_using_column", exact: true, src: "PRINT USING \"##.##\"; 1.5;\nPRINT , \"x\"\nPRINT USING \"## \"; 1, 2\n",
		want: " 1.50         x\n 1  2 \n"},
	{name: "print_write", exact: true, src: "A$ = \"b\"\nWRITE 1, A$, .5\n", want: "1,\"b\",.5\n"},
	{name: "fprint_semicolon", exact: true, want: "helloworld\nabcdef\n", src: openOut + `PRINT #1, "hello"; "world"
PRINT #1, "abc";
PRINT #1, "def"
CLOSE #1
OPEN "t.txt" FOR INPUT AS #1
WHILE NOT EOF(1)
LINE INPUT #1, L$
PRINT L$
WEND
`},
	{name: "fprint_comma", exact: true, src: openOut + "PRINT #1, \"a\", \"b\"\n" + showFile, want: "[a             b]\n"},
	{name: "fprint_using", exact: true, src: openOut + "PRINT #1, USING \"##.##\"; 3.14159\n" + showFile, want: "[ 3.14]\n"},
	{name: "fprint_number", exact: true, src: openOut + "PRINT #1, 5\nCLOSE #1\nOPEN \"t.txt\" FOR INPUT AS #1\nINPUT #1, X\nPRINT X\n", want: " 5 \n"},
	{name: "fprint_state", exact: true, want: "[ab  c 1 -.5 ]\n[]\n[ab]\n[  c]\n[1,\"q\",.5]\n", src: openOut + `PRINT #1, "a";
PRINT "";
PRINT #1, "b"; TAB(5); "c"; 1; -.5
PRINT #1,
PRINT #1, "ab"; TAB(1); SPC(2); "c"
WRITE #1, 1, "q", .5
` + showFile},
	{name: "fprint_big_double", exact: true, src: openOut + "D# = 1.5D+20\nPRINT #1, D#\nCLOSE #1\nOPEN \"t.txt\" FOR INPUT AS #1\nINPUT #1, E#\nPRINT E# = D#\n", want: "-1 \n"},
}

func TestBehaviourPrint(t *testing.T) {
	runBehaviour(t, printCases)
	runBehaviour(t, []behaviourCase{
		{name: "print_single_functions", vmSkip: vmNoSingle, exact: true, src: "S = .1\nPRINT ABS(S); SQR(2); 1 / 3; S ^ 2; SQR(2#); INT(123456789&); 1.5D+20\n",
			want: " .1  1.414214  .3333333  .01  1.414213562373095  123456789  1.5D+20 \n"},
		{name: "print_after_locate", vmSkip: vmNoScreen, exact: true, src: "PRINT \"abc\";\nLOCATE 2, 5\nPRINT TAB(7); \"x\"\n", want: "abc\x1b[2;5H  x\n"},
		{name: "print_after_cls", vmSkip: vmNoScreen, exact: true, src: "PRINT \"abc\";\nCLS\nPRINT TAB(3); \"x\"\n", want: "abc\x1b[2J\x1b[H  x\n"},
		{name: "print_after_input", exact: true, src: "INPUT A\nPRINT TAB(2); \"x\"\n", stdin: "1\n", want: "?  x\n"},
		{name: "fprint_errors", vmSkip: vmNoOnError, src: "ON ERROR GOTO h\nPRINT #1, \"x\"\nh:\nPRINT ERR\n", want: "52"},
	})
}
