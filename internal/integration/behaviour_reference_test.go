package integration

import "testing"

// The results are from PC-BASIC 2.0, an interpreter that is compatible with
// GW-BASIC. Lines whose result is different in QuickBASIC are left out: strings
// longer than 255 characters, OPEN "" and negative subscripts.
func TestReferenceInterpreter(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "reference_resume_in_nested_gosub", vmSkip: "ON ERROR",
			want: "77 150 160 after inner back 11 500 330",
			src: `10 OPEN "O",1,"OUT.TXT"
20 ON ERROR GOTO 200
30 GOSUB 100
40 PRINT#1,"back"
50 GOTO 300
100 GOSUB 150
110 PRINT#1,"after inner"
120 RETURN
150 ERROR 77
160 PRINT#1,"160"
170 RETURN
200 PRINT#1,ERR;ERL
210 RESUME 160
300 X=0
310 ON ERROR GOTO 400
320 GOSUB 500
330 PRINT#1,"330"
340 ON ERROR GOTO 0
350 CLOSE:OPEN "I",1,"OUT.TXT":WHILE NOT EOF(1):LINE INPUT#1,L$:PRINT L$:WEND:SYSTEM
400 PRINT#1,ERR;ERL:RESUME 330
500 Y=1/0:Z=SQR(-1):PRINT#1,"no"
510 RETURN
`},
		{name: "reference_error_codes", vmSkip: "ON ERROR",
			want: "30 5 40 5 50 5 60 6 70 9 80 4 90 53 100 52 110 5 120 5 140 5 150 200 160 55 170 54 0 190 5 210 5 220 6 230 6 240 6 260 53 270 53 280 54 290 54 300 6 320 5 330 52 340 54 350 63",
			src: `10 OPEN "O",1,"OUT.TXT"
20 ON ERROR GOTO 900
30 A=SQR(-1)
40 A=LOG(0)
50 A$=CHR$(256)
60 A%=40000
70 DIM B(3):B(4)=1
80 READ Q
90 OPEN "I",2,"NOFILE"
100 PRINT#5,"x"
110 A$=LEFT$("abc",-1)
120 A=ASC("")
140 A$=MID$("abc",0)
150 ERROR 200
160 OPEN "O",1,"X"
170 INPUT#1,A$
180 A=VAL("abc"):PRINT#1,A
190 A$=SPACE$(-1)
210 A=INSTR(0,"a","b")
220 A%=32767:A%=A%+1
230 A=EXP(100)
240 A=10^50
260 KILL "NOFILE"
270 NAME "NOFILE" AS "B"
280 FIELD#1,10 AS F$
290 A$=INPUT$(1,#1)
300 A=CINT(99999)
320 LOCATE 99,1
330 A=EOF(7)
340 GET#1,1
350 OPEN "R",2,"RND.DAT",10:GET#2,0
360 CLOSE:OPEN "I",1,"OUT.TXT":WHILE NOT EOF(1):LINE INPUT#1,L$:PRINT L$:WEND:SYSTEM
900 PRINT#1,ERL;ERR
910 RESUME NEXT
`},
		{name: "reference_resume_statement", vmSkip: "ON ERROR",
			want: "101 40 i 1 102 40 i 2 103 40 i 3 5 70 retry ok 60 75 same line",
			src: `10 OPEN "O",1,"OUT.TXT"
20 ON ERROR GOTO 100
30 FOR I=1 TO 3
40 ERROR I+100
50 PRINT#1,"i";I
60 NEXT
65 N=0
70 A=SQR(N-1):PRINT#1,"retry ok"
75 A=1:ERROR 60:PRINT#1,"same line"
80 CLOSE:OPEN "I",1,"OUT.TXT":WHILE NOT EOF(1):LINE INPUT#1,L$:PRINT L$:WEND:SYSTEM
100 PRINT#1,ERR;ERL
110 IF ERL=70 THEN N=1:RESUME
120 RESUME NEXT
`},
	})
}
