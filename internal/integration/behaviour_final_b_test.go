package integration

import "testing"

// TestBehaviourFinalB runs whole programs in the style of magazines and
// textbooks. The expected output was checked by hand.
func TestBehaviourFinalB(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		// Payroll with records and PRINT USING.
		{name: "payroll_report", exact: true,
			src: `' PAYROLL.BAS - weekly payroll report
DEFINT I-N
CONST MAXEMP = 5
CONST TAXRATE = .15
TYPE Employee
  EName AS STRING * 18
  Hours AS SINGLE
  Rate AS SINGLE
  Deps AS INTEGER
END TYPE
DECLARE SUB Heading (T$)
DECLARE FUNCTION Gross! (E AS Employee)
DIM Emp(1 TO MAXEMP) AS Employee
FOR I = 1 TO MAXEMP
  READ Emp(I).EName, Emp(I).Hours, Emp(I).Rate, Emp(I).Deps
NEXT I
CALL Heading("WEEKLY PAYROLL")
F$ = "\                \ ###.# $$##.## $$#,###.## #,###.## **$#,###.##"
TotalG# = 0: TotalN# = 0
FOR I = 1 TO MAXEMP
  G = Gross(Emp(I))
  T = (G - Emp(I).Deps * 12.5) * TAXRATE
  IF T < 0 THEN T = 0
  N! = G - T
  PRINT USING F$; Emp(I).EName; Emp(I).Hours; Emp(I).Rate; G; T; N!
  TotalG# = TotalG# + G
  TotalN# = TotalN# + N!
NEXT I
PRINT STRING$(70, "-")
PRINT USING "Total gross: $$###,###.##   Net: $$###,###.##"; TotalG#; TotalN#
PRINT USING "Average & is ##.##% of _#1"; "net"; TotalN# / TotalG# * 100
PRINT USING "+###.## "; 12.345; -7.5; 0
PRINT USING "###.##-"; -45.678; 45.678
PRINT USING "##.##^^^^ "; 1234.5; -.00123; 0
PRINT USING "###"; 12345
PRINT USING "! ! \  \"; "John"; "Quincy"; "Adams"
PRINT USING "#,###,###"; 1234567.8#
END
DATA "Adams, John", 40, 12.5, 2
DATA "Baker, Sue", 45.5, 10.25, 0
DATA Clark William, 12, 8, 9
DATA "Davis, Annabelle Louise", 60, 35.75, 4
DATA Evans, 0, 99.99, 1
SUB Heading (T$)
  PRINT TAB((70 - LEN(T$)) \ 2); T$
  PRINT "Employee"; TAB(20); "Hours"; TAB(29); "Rate"; TAB(37); "Gross"
  PRINT STRING$(70, 45)
END SUB
FUNCTION Gross! (E AS Employee)
  IF E.Hours > 40 THEN
    Gross! = 40 * E.Rate + (E.Hours - 40) * E.Rate * 1.5
  ELSE
    Gross! = E.Hours * E.Rate
  END IF
END FUNCTION
`,
			want: `                           WEEKLY PAYROLL
Employee           Hours    Rate    Gross
----------------------------------------------------------------------
Adams, John         40.0  $12.50    $500.00    71.25 ****$428.75
Baker, Sue          45.5  $10.25    $494.56    74.18 ****$420.38
Clark William       12.0   $8.00     $96.00     0.00 *****$96.00
Davis, Annabelle L  60.0  $35.75  $2,502.50   367.88 **$2,134.63
Evans                0.0  $99.99      $0.00     0.00 ******$0.00
----------------------------------------------------------------------
Total gross:    $3,593.06   Net:    $3,079.75
Average net is 85.71% of #1
 +12.35   -7.50   +0.00 
 45.68- 45.68 
 1.23E+03 -1.23E-03  0.00E+00 
%12345
J Q Adam
1,234,568
`},
		// RANDOM file with overlapping FIELDs and an index in arrays.
		{name: "field_catalog", exact: true, vmSkip: vmNoFields,
			src: `' Library catalog: FIELD file with index array, overlapping fields, MKS/MKL
DEFINT A-Z
DIM Idx$(20), Rn(20)
OPEN "LIB.DAT" AS #1 LEN = 48
FIELD #1, 48 AS All$
FIELD #1, 20 AS Ti$, 16 AS Au$, 2 AS Yr$, 4 AS Pr$, 4 AS Ct$, 2 AS Fl$
LSET All$ = STRING$(48, 0)
N = 0
DO
  READ T$, A$, Y, P!, C&
  IF T$ = "" THEN EXIT DO
  N = N + 1
  LSET Ti$ = T$: RSET Au$ = A$: LSET Yr$ = MKI$(Y): LSET Pr$ = MKS$(P!): LSET Ct$ = MKL$(C&)
  LSET Fl$ = "OK"
  PUT #1, N * 2
LOOP
DATA "Dune","Herbert",1965,7.95,1000000,"Emma","Austen",1815,3.5,12,"A Very Long Title Which Overflows","Someone",1999,.01,-5,"",,0,0,0
PRINT "Records:"; LOF(1) \ 48
FOR R = 1 TO LOF(1) \ 48
  GET #1, R
  IF Fl$ = "OK" THEN
    K = K + 1: Idx$(K) = Ti$: Rn(K) = R
    FOR J = K TO 2 STEP -1
      IF Idx$(J) < Idx$(J - 1) THEN SWAP Idx$(J), Idx$(J - 1): SWAP Rn(J), Rn(J - 1)
    NEXT
  END IF
NEXT
FOR I = 1 TO K
  GET #1, Rn(I)
  PRINT USING "## \                  \ & #### ##.## "; Rn(I); Ti$; Au$; CVI(Yr$); CVS(Pr$);
  PRINT CVL(Ct$)
NEXT
GET #1, 2: PRINT LEN(All$); MID$(All$, 1, 4); "/"; RIGHT$(All$, 2); ASC(MID$(All$, 37, 1)) + 256 * ASC(MID$(All$, 38, 1))
GET #1, 4: PRINT Ti$; " "; LTRIM$(Au$)
CLOSE #1
OPEN "LIB.DAT" FOR INPUT AS #1: PRINT LOF(1): CLOSE
KILL "LIB.DAT"
`,
			want: `Records: 6 
 6 A Very Long Title Wh          Someone 1999  0.01 -5 
 2 Dune                          Herbert 1965  7.95  1000000 
 4 Emma                           Austen 1815  3.50  12 
 48 Dune/OK 1965 
Emma                 Austen
 288 
`},
		// Line numbers, DATA, ERL, RESUME in all forms.
		{name: "data_on_error_erl", exact: true, vmSkip: vmNoOnError,
			src: `10 REM COMPUTED DATA AND ON ERROR WITH ERL
20 ON ERROR GOTO 1000
30 READ N
40 DIM A$(N),V(N)
50 FOR I=1 TO N+1
60 READ A$(I),V(I)
70 NEXT I
80 PRINT "READ";N;"ITEMS"
90 RESTORE 230
100 READ X$:PRINT X$
110 A=10:B=0
120 C=A/B
130 PRINT "C=";C
140 FOR I=1 TO 3:ON I GOTO 150,160,170
150 PRINT "ONE";:GOTO 180
160 PRINT "TWO";:GOTO 180
170 PRINT "THREE"
180 NEXT I
190 K=5:ON K GOTO 200,210
200 ERROR 77
210 PRINT "BYE":END
220 DATA 2,"ALPHA",1.5,BETA,2.5
230 DATA TAIL
1000 PRINT "ERR";ERR;"AT";ERL
1010 IF ERL=60 AND ERR=9 THEN RESUME 80
1015 IF ERL=60 THEN RESUME NEXT
1020 IF ERR=11 THEN B=4:RESUME
1030 RESUME NEXT
`,
			want: `ERR 9 AT 60 
READ 2 ITEMS
TAIL
ERR 11 AT 120 
C= 2.5 
ONETWOTHREE
ERR 77 AT 200 
BYE
`},
		// Long arithmetic, bases, bits, dates.
		{name: "big_numbers_dates", exact: true,
			src: `' Big numbers, base conversion, bit operations, date arithmetic
DECLARE FUNCTION ToBase$ (N&, B%)
DECLARE FUNCTION FromBase& (S$, B%)
DECLARE FUNCTION Julian& (D%, M%, Y%)
DECLARE SUB BigMul (A%(), Digits%, M%)
DIM A%(1 TO 100)
A%(1) = 1: Digits% = 1
FOR N% = 2 TO 30: BigMul A%(), Digits%, N%: NEXT
PRINT "30! = ";
FOR I% = Digits% TO 1 STEP -1
  PRINT CHR$(48 + A%(I%));
  IF (I% - 1) MOD 3 = 0 AND I% > 1 THEN PRINT ",";
NEXT
PRINT
READ N&
WHILE N& >= 0
  PRINT N&; ToBase$(N&, 2); " "; ToBase$(N&, 8); " "; ToBase$(N&, 16); " "; HEX$(N&); " "; OCT$(N&); " "; ToBase$(N&, 36)
  IF FromBase&(ToBase$(N&, 7), 7) <> N& THEN PRINT "BAD"
  READ N&
WEND
DATA 0, 1, 255, 4096, 65535, 2147483647, -1
DIM Days$(0 TO 6)
FOR I% = 0 TO 6: READ Days$(I%): NEXT
DATA Mon,Tue,Wed,Thu,Fri,Sat,Sun
J1& = Julian&(1, 1, 2000): J2& = Julian&(4, 7, 1976)
PRINT J1&; Days$(J1& MOD 7); J2&; " "; Days$(J2& MOD 7); J1& - J2&
Flags% = 0
FOR B% = 0 TO 15 STEP 5: IF B% < 15 THEN Flags% = Flags% OR 2 ^ B%
NEXT
PRINT Flags%; Flags% AND 32; Flags% AND NOT 32; (Flags% XOR &HFF); HEX$(NOT Flags%)
FOR B% = 14 TO 0 STEP -1: PRINT CHR$(48 + SGN(Flags% AND 2 ^ B%)); : NEXT: PRINT
PRINT -1 AND 255; -256 OR 15; &H7FFF AND &HF0F; &HFFFF AND &HF0
S$ = "Secret Message": K$ = "key": E$ = ""
FOR I% = 1 TO LEN(S$)
  E$ = E$ + CHR$(ASC(MID$(S$, I%, 1)) XOR ASC(MID$(K$, (I% - 1) MOD LEN(K$) + 1, 1)))
NEXT
FOR I% = 1 TO LEN(E$): PRINT RIGHT$("0" + HEX$(ASC(MID$(E$, I%))), 2); : NEXT
D$ = ""
FOR I% = 1 TO LEN(S$): D$ = D$ + CHR$(ASC(MID$(E$, I%, 1)) XOR ASC(MID$(K$, (I% - 1) MOD 3 + 1, 1))): NEXT
PRINT " "; D$
Crc& = 0
FOR I% = 1 TO LEN(S$)
  Crc& = (Crc& * 31 + ASC(MID$(S$, I%, 1))) MOD 65521
NEXT
PRINT "Hash"; Crc&
END
SUB BigMul (A%(), Digits%, M%)
  Carry& = 0
  FOR I% = 1 TO Digits%
    T& = CLNG(A%(I%)) * M% + Carry&
    A%(I%) = T& MOD 10: Carry& = T& \ 10
  NEXT
  DO WHILE Carry& > 0
    Digits% = Digits% + 1
    A%(Digits%) = Carry& MOD 10: Carry& = Carry& \ 10
  LOOP
END SUB
FUNCTION FromBase& (S$, B%)
  R& = 0
  FOR I% = 1 TO LEN(S$)
    R& = R& * B% + INSTR("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ", MID$(S$, I%, 1)) - 1
  NEXT
  FromBase& = R&
END FUNCTION
FUNCTION Julian& (D%, M%, Y%)
  A& = (14 - M%) \ 12
  YY& = Y% + 4800 - A&
  MM& = M% + 12 * A& - 3
  Julian& = D% + (153 * MM& + 2) \ 5 + 365 * YY& + YY& \ 4 - YY& \ 100 + YY& \ 400 - 32045
END FUNCTION
FUNCTION ToBase$ (N&, B%)
  T& = N&
  DO
    R$ = MID$("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ", T& MOD B% + 1, 1) + R$
    T& = T& \ B%
  LOOP WHILE T& > 0
  ToBase$ = R$
END FUNCTION
`,
			want: `30! = 265,252,859,812,191,058,636,308,480,000,000
 0 0 0 0 0 0 0
 1 1 1 1 1 1 1
 255 11111111 377 FF FF 377 73
 4096 1000000000000 10000 1000 1000 10000 35S
 65535 1111111111111111 177777 FFFF FFFF 177777 1EKF
 2147483647 1111111111111111111111111111111 17777777777 7FFFFFFF 7FFFFFFF 17777777777 ZIK0ZJ
 2451545 Sat 2442964  Sun 8581 
 1057  32  1025  1246 FBDE
000010000100001
 255 -241  3855  240 
38001A19000D4B281C1816180C00 Secret Message
Hash 47869 
`},
		// Commands from LINE INPUT, string arrays as parameters, sequential files.
		{name: "line_editor", exact: true,
			src: `' Mini text editor / file pager: arrays of strings, insert/delete lines, search & replace, save/load
DEFINT A-Z
DECLARE SUB InsLine (B() AS STRING, N, At, T$)
DECLARE SUB DelLine (B() AS STRING, N, At)
DIM Buf(1 TO 30) AS STRING
N = 0
DO
  LINE INPUT "*"; C$
  Op$ = UCASE$(LEFT$(C$, 1)): Arg$ = LTRIM$(MID$(C$, 2)): L = VAL(Arg$)
  SELECT CASE Op$
    CASE "I"
      P = INSTR(Arg$, " ")
      IF L < 1 OR L > N + 1 THEN PRINT "?range" ELSE InsLine Buf(), N, L, MID$(Arg$, P + 1)
    CASE "D": IF L < 1 OR L > N THEN PRINT "?range" ELSE DelLine Buf(), N, L
    CASE "L": FOR I = 1 TO N: PRINT USING "##|&"; I; Buf(I): NEXT
    CASE "R"
      S1 = INSTR(Arg$, "/"): S2 = INSTR(S1 + 1, Arg$, "/")
      F$ = LEFT$(Arg$, S1 - 1): T$ = MID$(Arg$, S1 + 1, S2 - S1 - 1): K = 0
      FOR I = 1 TO N
        P = 1
        DO
          P = INSTR(P, Buf(I), F$)
          IF P = 0 THEN EXIT DO
          Buf(I) = LEFT$(Buf(I), P - 1) + T$ + MID$(Buf(I), P + LEN(F$))
          P = P + LEN(T$): K = K + 1
        LOOP
      NEXT
      PRINT K; "replaced"
    CASE "S"
      OPEN Arg$ FOR OUTPUT AS #1: FOR I = 1 TO N: PRINT #1, Buf(I): NEXT: CLOSE #1
    CASE "O"
      N = 0: OPEN Arg$ FOR INPUT AS #1
      DO UNTIL EOF(1): N = N + 1: LINE INPUT #1, Buf(N): LOOP: CLOSE #1
      PRINT N; "lines"
    CASE "Q": EXIT DO
    CASE ELSE: PRINT "?"
  END SELECT
LOOP
END
SUB DelLine (B() AS STRING, N, At)
  FOR I = At TO N - 1: B(I) = B(I + 1): NEXT
  B(N) = "": N = N - 1
END SUB
SUB InsLine (B() AS STRING, N, At, T$)
  FOR I = N TO At STEP -1: B(I + 1) = B(I): NEXT
  B(At) = T$: N = N + 1
END SUB
`,
			stdin: `i 1 the cat
i 2 a the the
i 1 first, "line"
i 9 x
l
r the/XX/
s f.txt
d 1
d 7
l
o f.txt
l
z
q
`,
			want: `****?range
* 1|first, "line"
 2|the cat
 3|a the the
* 3 replaced
***?range
* 1|XX cat
 2|a XX XX
* 3 lines
* 1|first, "line"
 2|XX cat
 3|a XX XX
*?
*`},
	})
}
