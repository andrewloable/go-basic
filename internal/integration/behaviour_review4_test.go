package integration

import "testing"

// Programs that combine numeric conversion, array bounds, statics, records,
// NEXT lists, by-reference arguments and names with a type suffix.
func TestBehaviourReview4(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "static_record_array_with_bounds", src: `TYPE T
N AS INTEGER
V AS SINGLE
END TYPE
FOR I = 1 TO 3: CALL S: NEXT
SUB S
STATIC A(5 TO 7) AS T, K%
K% = K% + 1
A(5).N = A(5).N + 1.6
A(7).V = A(7).V + K%
PRINT A(5).N; A(7).V;
END SUB
`, want: "2 1 4 3 6 6"},
		{name: "element_with_bounds_other_type", src: `DIM A(5 TO 7), B%(-3 TO -1, 2 TO 3), C#(9 TO 10)
A(6) = 10: B%(-2, 3) = 20: C#(10) = 30
CALL Add(A(6)): CALL Add(B%(-2, 3)): CALL Add(C#(10))
PRINT A(6); B%(-2, 3); C#(10)
SUB Add(X)
X = X + 1.5
END SUB
`, want: "11.5 22 31.5"},
		{name: "nested_record_field_other_type", src: `TYPE A
N AS INTEGER
END TYPE
TYPE B
Z AS A
END TYPE
DIM P(1 TO 2) AS B
CALL S(P(2).Z.N)
PRINT P(1).Z.N; P(2).Z.N
SUB S(X)
X = 2.7
END SUB
`, want: "0 3"},
		{name: "read_every_kind_defint", src: `DEFINT A-Z
DIM SHARED G, H(1 TO 2) AS LONG
CALL S
PRINT G%; H(2);
CALL T
SUB S
READ G, H&(2)
END SUB
SUB T
STATIC K AS INTEGER, W$(2 TO 3), Z(1 TO 1) AS DOUBLE
DIM L AS SINGLE
READ K%, W$(3), Z(1), L!
PRINT K; W$(3); Z(1); L
END SUB
DATA 1.5, 2.6, 3.5, x, 5.5, 6.5
`, want: "2 3 4 x 5.5 6.5"},
		{name: "sub_static_goto_gosub", src: `FOR I = 1 TO 2: CALL S: NEXT
PRINT "end"
SUB S STATIC
DIM A(3 TO 5)
again:
N = N + 1
GOSUB show
IF N MOD 3 <> 0 THEN GOTO again
EXIT SUB
show:
A(4) = A(4) + N
PRINT A(4);
RETURN
END SUB
`, want: "1 3 6 10 15 21 end"},
		{name: "next_list_static_in_if", src: `CALL S: CALL S
PRINT "end"
SUB S
STATIC N%
IF N% < 5 THEN
FOR I% = -1 TO 0
FOR J = I% TO 0
GOSUB count
NEXT J, I%
PRINT N%;
END IF
EXIT SUB
count: N% = N% + 1.4: RETURN
END SUB
`, want: "3 6 end"},
	})
}
