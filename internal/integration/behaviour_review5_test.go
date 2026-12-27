package integration

import "testing"

// Combinations of the output, input and string features. These programs also
// run on the VM.
var review5Cases = []behaviourCase{
	// $IF in a SUB and across a block, PRINT # USING and quoted bytes read back
	// with INPUT #, MID$ on the result, TAB with a named constant.
	{name: "review5_file_roundtrip", exact: true, src: `%W = 20
CALL Save(2)
OPEN "t.txt" FOR INPUT AS #1
WHILE NOT EOF(1)
INPUT #1, X, B$
MID$(B$, 2, 1) = ";"
PRINT USING "[#.###]"; X;
PRINT TAB(%W); B$; ASC(RIGHT$(B$, 1)), LEN(B$)
WEND
SUB Save (N)
OPEN "t.txt" FOR OUTPUT AS #1
$IF %W > 10
FOR I = 1 TO N
$ELSE
FOR I = 1 TO 9
$ENDIF
PRINT #1, USING "##.#^^^^"; I / 3;
PRINT #1, ","; CHR$(34); "x,y"; CHR$(200 + I); CHR$(34)
NEXT
CLOSE #1
END SUB
`, want: "[0.330]            x;y\xc9 201                4 \n[0.670]            x;y\xca 202                4 \n"},
	{name: "review5_bytes", exact: true, src: "A$ = \"\xc9\" + CHR$(205) + \"\xbb\"\nMID$(A$, 2, 1) = CHR$(219)\n" +
		"PRINT A$, UCASE$(CHR$(130) + \"a\"); STRING$(2, A$); LEN(MKI$(-1) + A$)\nPRINT USING \"\xba\\ \\\xba\"; A$ + \"z\"\n",
		want: "\xc9\xdb\xbb           \x82A\xc9\xc9 5 \n\xba\xc9\xdb\xbb\xba\n"},
}

func TestBehaviourReview5(t *testing.T) {
	runBehaviour(t, review5Cases)
	runBehaviour(t, []behaviourCase{
		// The column after INPUT, PRINT USING, CLS and LOCATE without a row.
		{name: "review5_column", vmSkip: vmNoScreen, exact: true, stdin: "x\n", src: `PRINT 1, 2;
INPUT A$
PRINT 3, A$
PRINT USING "###"; 5;
PRINT TAB(10); "z";
CLS
PRINT , "q";
LOCATE , 5
PRINT TAB(8); "r"
`, want: " 1             2 ?  3            x\n  5      z\x1b[2J\x1b[H              q\x1b[5G   r\n"},
		{name: "review5_mid_errors", vmSkip: vmNoOnError, src: `ON ERROR GOTO h
A$ = "abc"
MID$(A$, 4) = "x"
MID$(A$, 0) = "x"
MID$(A$, 2, 0) = "x"
MID$(A$, 3, 5) = "xyz"
PRINT A$
END
h: PRINT "err"; ERR
RESUME NEXT
`, want: "err 5 err 5 abx"},
	})
}
