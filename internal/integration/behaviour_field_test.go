package integration

import "testing"

// FIELD layouts, and GET and PUT with a variable.
func TestBehaviourField(t *testing.T) {
	const record = `TYPE REC
  N AS INTEGER
  S AS STRING * 4
  D AS DOUBLE
END TYPE
DIM R(3) AS REC
`
	runBehaviour(t, skipVM(vmNoFields, []behaviourCase{
		{name: "field_two_layouts_and_binary", exact: true, want: "[ab  cd  ]\n 258  2 \n", src: `OPEN "r.dat" FOR RANDOM AS #1 LEN = 8
FIELD #1, 4 AS A$, 4 AS B$
FIELD #1, 8 AS W$
LSET A$ = "ab"
LSET B$ = "cd"
PUT #1, 1
F = 1
GET #F, 1
PRINT "[" + W$ + "]"
CLOSE
OPEN "b.dat" FOR BINARY AS #1
N% = 258
PUT #1, 1, N%
M% = 0
GET #1, 1, M%
PRINT M%; LOF(1)
`},
		{name: "field_get_in_sub", want: "[one ] [two ] [local]", src: `OPEN "r.dat" FOR RANDOM AS #1 LEN = 4
FIELD #1, 4 AS A$
LSET A$ = "one"
PUT #1, 1
LSET A$ = "two"
PUT #1, 2
CALL Fetch(1)
PRINT "[" + A$ + "]"
CALL Fetch(2)
PRINT "[" + A$ + "]"
CALL Own
SUB Fetch(N)
GET #1, N
END SUB
SUB Own
A$ = "local"
GET #1, 1
PRINT "[" + A$ + "]"
END SUB
`},
		{name: "field_in_sub_by_reference", want: "[one ]", src: `OPEN "r.dat" FOR RANDOM AS #1 LEN = 4
CALL Lay(A$)
LSET A$ = "one"
PUT #1, 1
LSET A$ = ""
GET #1, 1
PRINT "[" + A$ + "]"
SUB Lay(P$)
FIELD #1, 4 AS P$
END SUB
`},
		{name: "field_array_element", want: "[one two ] [one ] [two ]", src: `DIM N$(2)
OPEN "r.dat" FOR RANDOM AS #1 LEN = 8
FOR I = 1 TO 2
FIELD #1, (I - 1) * 4 AS D$, 4 AS N$(I)
NEXT I
FIELD #1, 8 AS W$
LSET N$(1) = "one"
LSET N$(2) = "two"
PUT #1, 1
LSET W$ = ""
GET #1, 1
PRINT "[" + W$ + "]"
PRINT "[" + N$(1) + "]"
PRINT "[" + N$(2) + "]"
`},
		{name: "lset_array_element", want: "[ab ] [ cd] [xyzw]", src: `DIM A$(3)
I = 2
A$(I) = "12345"
LSET A$(I) = "ab"
PRINT "[" + A$(2) + "]"
RSET A$(I) = "cd"
PRINT "[" + A$(2) + "]"
A$(3) = "1234"
LSET A$(I + 1) = "xyzwv"
PRINT "[" + A$(3) + "]"
`},
		{name: "put_get_types", want: "23 -2 -70000 1.5 -2.25 hello 23 -1", src: `OPEN "b.dat" FOR BINARY AS #1
A% = -2: B& = -70000: C! = 1.5: D# = -2.25: E$ = "hello"
PUT #1, 1, A%
PUT #1, , B&
PUT #1, , C!
PUT #1, , D#
PUT #1, , E$
PRINT LOF(1)
A% = 0: B& = 0: C! = 0: D# = 0: E$ = "....."
GET #1, 19, E$
GET #1, 1, A%
GET #1, , B&
GET #1, , C!
GET #1, , D#
PRINT A%; " "; B&; " "; C!; " "; D#; " "; E$
GET #1, 23, A%
PRINT LOF(1); EOF(1)
`},
		{name: "put_get_record", want: "28 2.5 [cd ] 7 1.5 [ab ] 5", src: record + `OPEN "r.dat" FOR RANDOM AS #1 LEN = 14
R(1).N = 5
R(1).S = "ab"
R(1).D = 1.5
R(2).N = 7
R(2).S = "cd"
R(2).D = 2.5
PUT #1, 1, R(1)
PUT #1, , R(2)
PRINT LOF(1)
GET #1, 2, R(1)
GET #1, 1, R(3)
PRINT R(1).D; "["; R(1).S; "]"; R(1).N
PRINT R(3).D; "["; R(3).S; "]"; R(3).N
`},
		{name: "put_record_too_long", want: "err 59", src: record + `ON ERROR GOTO H
OPEN "r.dat" FOR RANDOM AS #1 LEN = 13
PUT #1, 1, R(1)
END
H:
PRINT "err"; ERR
END
`},
		{name: "fixed_string", want: "5 [ab ] [ x]", src: `DIM S AS STRING * 5
S = "ab"
OPEN "b.dat" FOR BINARY AS #1
PUT #1, 1, S
PRINT LOF(1)
S = ""
GET #1, 1, S
PRINT "[" + S + "]"
RSET S = "x"
PRINT "[" + S + "]"
`},
		{name: "get_into_parameter", want: "258", src: `OPEN "b.dat" FOR BINARY AS #1
N% = 258
PUT #1, 1, N%
CALL Fetch(M%)
PRINT M%
SUB Fetch(P%)
GET #1, 1, P%
END SUB
`},
	}))
}
