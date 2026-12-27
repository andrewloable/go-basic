package integration

import "testing"

// Combinations of the virtual machine, names and constants, and rounding.
func TestBehaviourReview7(t *testing.T) {
	const record = "CONST N = 2.7\nTYPE T\nF AS STRING * N\nK AS INTEGER\nEND TYPE\n"
	runBehaviour(t, []behaviourCase{
		{name: "recursion_local_array", want: "1 2 3 3 2 1", src: `CALL R(1)
SUB R(N)
DIM A(3)
A(1) = N
PRINT N;
IF N < 3 THEN CALL R(N + 1)
PRINT A(1);
END SUB
`},
		{name: "by_reference_two_levels", want: "12 8", src: `X = 1: Y% = 1
CALL A(X)
CALL C(Y%)
PRINT X; Y%
SUB A(P)
P = P + 1
CALL B(P)
P = P * 2
END SUB
SUB B(Q)
Q = Q * 3
END SUB
SUB C(P)
P = P + 1.5
CALL D(P)
END SUB
SUB D(Q#)
Q# = Q# * 3
END SUB
`},
		{name: "gosub_in_sub", want: "5 6 3 2 1 done", src: `CALL S
CALL R(3)
PRINT "done"
SUB S
X = 5
GOSUB L
GOSUB M
PRINT "wrong"
EXIT SUB
L: PRINT X;
X = X + 1
RETURN
M: PRINT X;
EXIT SUB
END SUB
SUB R(N)
IF N = 0 THEN EXIT SUB
GOSUB L
CALL R(N - 1)
EXIT SUB
L: PRINT N;
RETURN
END SUB
`},
		{name: "exit_sub_in_for_and_select", want: "1 2 0", src: `CALL S
PRINT I
SUB S
FOR I = 1 TO 5
SELECT CASE I
CASE 3
EXIT SUB
CASE ELSE
PRINT I;
END SELECT
NEXT
END SUB
`},
		{name: "fraction_const_bound_and_length", want: "3 5 [ab ] 3", src: `CONST N = 2.7
DIM A(N TO 5) AS STRING * N
A(3) = "ab"
PRINT LBOUND(A); UBOUND(A); "["; A(3); "]"; LEN(A(4))
`},
		{name: "fixed_field_elements_by_reference", want: "[abc][de ][x  ]", src: record + `DIM P(2) AS T
X = .6
CALL S(P(X).F, P(X + 1).F)
PRINT "["; P(1).F; "]["; P(2).F; "]";
CALL R(P(2))
PRINT "["; P(2).F; "]"
SUB S(A$, B$)
A$ = "abcd": B$ = "de"
END SUB
SUB R(Q AS T)
Q.F = "x"
END SUB
`},
		{name: "read_into_fixed_fields", want: "[abc][z  ] 5 2 [de ]", src: record + `DIM P(3) AS T, Q AS T
READ P(1.4).F, Q.F, Q.K
CALL R(P(2).F, P(2).K)
PRINT "["; P(1).F; "]["; Q.F; "]"; Q.K; P(2).K; "["; P(2).F; "]"
DATA abcdef, z, 4.6, defg, 2.5
SUB R(A$, B%)
READ A$, B%
A$ = LEFT$(A$, 2)
END SUB
`},
		{name: "for_suffix_in_sub", want: "1 2 3 4 4 4", src: `DIM SHARED G AS INTEGER
CALL S(K%)
PRINT K%; G
SUB S(P AS INTEGER)
DIM I AS INTEGER, J AS LONG
FOR I% = 1 TO 3
FOR J& = 1 TO 1
PRINT I;
NEXT J, I
PRINT I%;
FOR P% = 1 TO 3
NEXT P
FOR G% = 1 TO 3
NEXT G
END SUB
`},
		{name: "redim_shared_and_parameter", want: "7 7 9 4 9", src: `REDIM SHARED A(3)
DIM Z(4)
A(1) = 7
CALL S(A())
PRINT A(1);
Z(1) = 9
CALL T(Z())
SUB S(B())
PRINT B(1); A(1);
B(1) = 9
END SUB
SUB T(A())
PRINT UBOUND(A); A(1)
END SUB
`},
		{name: "const_hidden_and_local", want: "3 5 9 10", src: `CONST N% = 10
CALL S(3)
CALL L
DIM A(N)
PRINT UBOUND(A)
SUB S(N)
DIM A(N)
PRINT UBOUND(A);
END SUB
SUB L
CONST N = 4.6
DIM A(N)
PRINT UBOUND(A);
PRINT 9;
END SUB
`},
		{name: "erase_param_const_suffix_bound", want: "0 3", src: `CONST N% = 2.6
DIM A(N)
A(3) = 5
CALL S(A())
PRINT A(3); UBOUND(A)
SUB S(M())
ERASE M
END SUB
`},
	})
}
