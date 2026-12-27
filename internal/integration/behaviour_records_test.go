package integration

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
	"github.com/andrewloable/go-basic/internal/vm"
)

const (
	typePT  = "TYPE PT\nX AS INTEGER\nN AS STRING * 10\nEND TYPE\n"
	typeBox = typePT + "TYPE BOX\nW AS LONG\nP AS PT\nEND TYPE\n"
)

// recordCases run in the generated Go program and in the VM.
var recordCases = []behaviourCase{
	{name: "udt_copy", want: "4 HI", src: typePT + "DIM P AS PT, Q AS PT\nP.X = 4\nP.N = \"HI\"\nQ = P\nPRINT Q.X; Q.N\n"},
	{name: "udt_array", want: "6", src: typePT + "DIM R(3) AS PT\nR(1).X = 6\nPRINT R(1).X\n"},
	{name: "udt_copy_is_value", want: "4 9", src: typePT + "DIM P AS PT, Q AS PT\nP.X = 4\nQ = P\nP.X = 9\nPRINT Q.X; P.X\n"},
	{name: "udt_param", want: "7 ab", src: typePT + "DIM P AS PT\nP.X = 7\nP.N = \"ab\"\nCALL S(P)\nSUB S (A AS PT)\nPRINT A.X; A.N\nEND SUB\n"},
	{name: "dotted_plain_name", want: "3", src: "my.var = 3\nPRINT my.var\n"},

	{name: "param_changed", want: "8 5 6 5", src: typeBox + `DIM P AS PT, R(2) AS PT, B AS BOX
P.X = 7
CALL S(P)
R(2).X = 4
I = 2
CALL S(R(I))
B.P.X = 5
CALL S(B.P)
PRINT P.X; R(2).X; B.P.X;
CALL S((R(2)))
PRINT R(2).X
SUB S (A AS PT)
A.X = A.X + 1
END SUB
`},
	{name: "param_field", want: "6 b", src: typePT + "DIM P AS PT\nP.X = 5\nCALL S(P.X, P.N)\nPRINT P.X; P.N\nSUB S (A%, B$)\nA% = A% + 1\nB$ = \"b\"\nEND SUB\n"},
	{name: "param_array", want: "5 z", src: typePT + "DIM R(3) AS PT\nR(2).X = 4\nCALL S(R())\nPRINT R(2).X; R(2).N\nSUB S (A() AS PT)\nA(2).X = A(2).X + 1\nA(2).N = \"z\"\nEND SUB\n"},
	{name: "nested", want: "1 70000 2 1 c 2", src: typeBox + `DIM A AS BOX, B AS BOX, P AS PT, R(2) AS BOX
A.W = 70000
A.P.X = 1
B = A
A.P.X = 2
PRINT B.P.X; B.W; A.P.X;
R(1) = B
P = R(1).P
R(1).P.X = 2
R(1).P.N = "c"
PRINT P.X; R(1).P.N; R(1).P.X
`},
	{name: "array_2d", want: "3 a 0", src: typePT + "DIM R(2, 3) AS PT, P AS PT\nP.X = 3\nP.N = \"a\"\nR(1, 2) = P\nPRINT R(1, 2).X; R(1, 2).N; R(2, 1).X\n"},
	{name: "array_element_copy", want: "5 1 5", src: typePT + "DIM R(3) AS PT, P AS PT\nR(1).X = 5\nR(2) = R(1)\nR(1).X = 1\nP = R(2)\nPRINT R(2).X; R(1).X; P.X\n"},
	{name: "swap_records", want: "2 1 4 3", src: typePT + "DIM P AS PT, Q AS PT, R(2) AS PT\nP.X = 1\nQ.X = 2\nSWAP P, Q\nR(1).X = 3\nR(2).X = 4\nSWAP R(1), R(2)\nPRINT P.X; Q.X; R(1).X; R(2).X\n"},
	{name: "field_types", want: "2 3 1.5", src: "TYPE T\nA AS INTEGER\nB AS LONG\nC AS DOUBLE\nEND TYPE\nDIM P AS T, R(1) AS T\nI = 2\nP.A = I\nR(1).B = I + 1\nP.C = I - .5\nPRINT P.A; R(1).B; P.C\n"},
	{name: "field_statements", want: "4 8 2 abXd z", src: typePT + "DIM P AS PT, R(2) AS PT\nREAD P.X, R(1).X, P.N\nINCR P.X\nDECR R(1).X, 2\nR(2).X = 2\nMID$(P.N, 3, 1) = \"X\"\nR(1).N = \"y\"\nMID$(R(1).N, 1) = \"z\"\nPRINT P.X; R(1).X; R(2).X; P.N; \" \"; R(1).N\nDATA 3, 10, abcd\n"},
	{name: "field_input", want: "? 2 5 x", stdin: "2,5,x\n", src: typePT + "DIM R(3) AS PT\nINPUT I, R(1).X, R(1).N\nPRINT I; R(1).X; R(1).N\n"},
	{name: "spelling_and_keywords", want: "1 2 3", src: "TYPE Item\nName AS INTEGER\nColour AS INTEGER\nEND TYPE\nDIM It AS Item, R(1) AS ITEM\nIT.NAME = 1\nit.colour = 2\nR(1).name = 3\nPRINT It.Name; It.COLOUR; r(1).Name\n"},
	{name: "type_and_variable_same_name", want: "1 5", src: "TYPE P\nX AS INTEGER\nEND TYPE\nDIM P AS P, Q AS P\nP.X = 1\nQ = P\nX = 5\nPRINT Q.X; X\n"},

	{name: "shared_dim", want: "3 9", src: typePT + "DIM SHARED P AS PT, R(2) AS PT\nP.X = 2\nCALL S\nPRINT P.X; R(1).X\nSUB S\nP.X = P.X + 1\nR(1).X = 9\nEND SUB\n"},
	{name: "shared_statement", want: "3", src: typePT + "DIM P AS PT\nP.X = 2\nCALL S\nPRINT P.X\nSUB S\nSHARED P\nP.X = P.X + 1\nEND SUB\n"},
	{name: "shared_as_type", want: "3 8", src: typePT + "DIM P AS PT, R(2) AS PT\nP.X = 2\nCALL S\nPRINT P.X; R(2).X\nSUB S\nSHARED P AS PT, R() AS PT\nP.X = P.X + 1\nR(2).X = 8\nEND SUB\n"},
	{name: "common_shared_as_type", want: "3", src: typePT + "COMMON SHARED P AS PT\nP.X = 2\nCALL S\nPRINT P.X\nSUB S\nP.X = P.X + 1\nEND SUB\n"},
	{name: "shared_as_simple", want: "4 a", src: "N = 1\nCALL S\nPRINT N; T\nSUB S\nSHARED N AS INTEGER, T AS STRING\nN = N + 3\nT = \"a\"\nEND SUB\n"},
	{name: "not_shared", want: "1 5", src: typePT + "DIM P AS PT\nP.X = 1\nCALL S\nPRINT P.X;\nCALL T\nSUB S\nDIM P AS PT\nP.X = 3\nEND SUB\nSUB T\nP.X = 5\nPRINT P.X\nEND SUB\n"},
	{name: "static_as_type", want: "1 a 2 aa", src: typePT + "CALL S\nCALL S\nSUB S\nSTATIC P AS PT\nP.X = P.X + 1\nP.N = RTRIM$(P.N) + \"a\"\nPRINT P.X; P.N; \" \";\nEND SUB\n"},
	{name: "static_as_simple", want: "2 x 4 xx", src: "CALL S\nCALL S\nSUB S\nSTATIC N AS INTEGER, T AS STRING\nN = N + 2\nT = T + \"x\"\nPRINT N; T; \" \";\nEND SUB\n"},
	{name: "static_bounds", want: "1 1 2 2 3 3", src: "CALL S\nCALL S\nCALL S\nSUB S\nSTATIC N(20), M(2, 15) AS INTEGER\nN(15) = N(15) + 1\nM(2, 12) = M(2, 12) + 1\nPRINT N(15); M(2, 12)\nEND SUB\n"},
	{name: "static_bounds_record", want: "1 2", src: typePT + "CALL S\nCALL S\nSUB S\nSTATIC R(20) AS PT\nR(15).X = R(15).X + 1\nPRINT R(15).X\nEND SUB\n"},
	{name: "local_as_type", want: "1 0 1 0 9", src: typePT + "DIM SHARED P AS PT\nP.X = 9\nCALL S\nCALL S\nPRINT P.X\nSUB S\nLOCAL P AS PT, N AS LONG\nP.X = P.X + 1\nPRINT P.X; N\nEND SUB\n"},
	{name: "sub_before_dim", want: "3", src: typePT + "SUB S\nP.X = P.X + 1\nEND SUB\nDIM SHARED P AS PT\nP.X = 2\nCALL S\nPRINT P.X\n"},
}

func TestBehaviourRecords(t *testing.T) {
	runBehaviour(t, recordCases)
	runBehaviour(t, []behaviourCase{
		{name: "clear", want: "0 [ ] 0", src: typePT + "DIM P AS PT\nP.X = 4\nP.N = \"a\"\nA = 1\nCLEAR\nPRINT P.X; \"[\"; P.N; \"]\"; A\n"},
		{name: "put_get_scalar", vmSkip: vmNoFields, want: "12 12 4 [HI ]", src: typePT + `DIM P AS PT, Q AS PT
OPEN "r.dat" FOR RANDOM AS #1 LEN = LEN(P)
P.X = 4
P.N = "HI"
PUT #1, 1, P
GET #1, 1, Q
PRINT LEN(P); LOF(1); Q.X; "["; Q.N; "]"
`},
		{name: "put_get_nested", vmSkip: vmNoFields, want: "16 70000 5 [ab ]", src: typeBox + `DIM A AS BOX, B AS BOX
A.W = 70000
A.P.X = 5
A.P.N = "ab"
OPEN "b.dat" FOR BINARY AS #1
PUT #1, 1, A
GET #1, 1, B
PRINT LOF(1); B.W; B.P.X; "["; B.P.N; "]"
`},
		{name: "put_get_field", vmSkip: vmNoFields, want: "2 258", src: typePT + "DIM P AS PT, Q AS PT\nP.X = 258\nOPEN \"b.dat\" FOR BINARY AS #1\nPUT #1, 1, P.X\nGET #1, 1, Q.X\nPRINT LOF(1); Q.X\n"},
		{name: "get_record_param", vmSkip: vmNoFields, want: "4", src: typePT + "DIM P AS PT, Q AS PT\nP.X = 4\nOPEN \"b.dat\" FOR BINARY AS #1\nPUT #1, 1, P\nCALL Fetch(Q)\nPRINT Q.X\nSUB Fetch (A AS PT)\nGET #1, 1, A\nEND SUB\n"},
		{name: "lset", vmSkip: vmNoFields, want: "[ab ] [ ab] 4", src: typePT + "DIM P AS PT, Q AS PT\nP.X = 4\nLSET P.N = \"ab\"\nPRINT \"[\"; P.N; \"]\"\nRSET P.N = \"ab\"\nLSET Q = P\nPRINT \"[\"; Q.N; \"]\"; Q.X\n"},
		{name: "file_input", want: "5 x", src: typePT + "DIM P AS PT, R(1) AS PT\nOPEN \"a.txt\" FOR OUTPUT AS #1\nWRITE #1, 5, \"x\"\nCLOSE\nOPEN \"a.txt\" FOR INPUT AS #1\nINPUT #1, P.X, R(1).N\nPRINT P.X; R(1).N\n"},
		{name: "deffn_and_gosub", want: "6 3", src: typePT + "DIM P AS PT\nDEF FNA(K) = K * P.X\nP.X = 2\nPRINT FNA(3);\nGOSUB L\nPRINT P.X\nEND\nL:\nP.X = 3\nRETURN\n"},
		{name: "static_bounds_trapped", vmSkip: vmNoOnError, want: "1 2", src: "ON ERROR GOTO H\nCALL S\nCALL S\nEND\nH:\nPRINT \"err\"\nEND\nSUB S\nSTATIC N(3)\nN(2) = N(2) + 1\nPRINT N(2)\nEND SUB\n"},
		{name: "static_arr_type", want: "1 2", src: "CALL S\nCALL S\nSUB S\nSTATIC A() AS INTEGER\nDIM A(20)\nA(15) = A(15) + 1\nPRINT A(15)\nEND SUB\n"},
		{name: "static_arr_type_auto", want: "1 2", src: "CALL S\nCALL S\nSUB S\nSTATIC A() AS INTEGER\nA(5) = A(5) + 1\nPRINT A(5)\nEND SUB\n"},
		{name: "local_arr_type", want: "1 1", src: "CALL S\nCALL S\nSUB S\nLOCAL A() AS LONG\nDIM A(20)\nA(15) = A(15) + 1\nPRINT A(15)\nEND SUB\n"},
		{name: "main_static", want: "7 2", src: typePT + "STATIC A(20) AS PT, P AS PT\nA(15).X = 7\nP.X = 2\nPRINT A(15).X; P.X\n"},
		{name: "common_dim", want: "7", src: "COMMON SHARED A() AS INTEGER\nDIM A(20) AS INTEGER\nA(15) = 7\nCALL S\nSUB S\nPRINT A(15)\nEND SUB\n"},
		{name: "redim_rec", want: "0 4", src: typePT + "REDIM A(2) AS PT\nA(1).X = 7\nREDIM A(20) AS PT\nA(15).X = 4\nPRINT A(1).X; A(15).X\n"},
		{name: "fn_arg", want: "6", src: typePT + "DIM P AS PT\nP.X = 3\nPRINT F(P)\nFUNCTION F (A AS PT)\nF = A.X * 2\nEND FUNCTION\n"},
		{name: "types_in_expr", want: "yes 9", src: typePT + "DIM P AS PT\nP.X = 3\nP.N = \"q\"\nIF P.X = 3 AND RTRIM$(P.N) = \"q\" THEN PRINT \"yes\"\nFOR I = 1 TO P.X\nK = K + P.X\nNEXT\nPRINT K\nSELECT CASE P.X\nCASE 4\nPRINT \"no\"\nEND SELECT\n"},
		{name: "trapped", vmSkip: vmNoOnError, want: "err 4", src: typePT + "DIM P AS PT\nON ERROR GOTO H\nP.X = 4\nP.X = 1 / 0\nEND\nH:\nPRINT \"err\"; P.X\nEND\n"},
	})
}

func TestRecordsVM(t *testing.T) {
	for _, tc := range recordCases {
		t.Run(tc.name, func(t *testing.T) {
			p := parser.New(lexer.New(tc.src))
			prog := p.ParseProgram()
			c := vm.NewCompiler(nil)
			chunk, err := c.Compile(prog)
			if err != nil || len(p.Errors()) > 0 {
				t.Fatalf("parse errors %v, error %v", p.Errors(), err)
			}
			var out strings.Builder
			m := vm.NewVM(chunk)
			m.SetInput(strings.NewReader(tc.stdin))
			m.SetOutput(&out)
			m.SetDataPool(c.DataPool())
			if err := m.Run(); err != nil {
				t.Fatal(err)
			}
			if got, want := norm(out.String()), norm(tc.want); got != want {
				t.Errorf("got  %q\nwant %q", got, want)
			}
		})
	}
}

// Mistakes with records are errors with a line number in both backends.
func TestRecordErrors(t *testing.T) {
	const dims = typeBox + "DIM P AS PT, B AS BOX\n"
	for _, tc := range []struct{ name, src, want, vmWant string }{
		{"other_type", dims + "P = B\n", "line 10: type mismatch", "type mismatch"},
		{"number_to_record", dims + "P = 5\n", "line 10: type mismatch", "type mismatch"},
		{"record_to_number", dims + "A = P\n", "line 10: type mismatch", "type mismatch"},
		{"print_record", dims + "PRINT P\n", "line 10: type mismatch", "type mismatch"},
		{"unknown_field", dims + "P.Y = 5\n", "line 10: TYPE PT has no field Y", "TYPE PT has no simple field Y"},
		{"wrong_argument", dims + "CALL S(B)\nSUB S (A AS PT)\nEND SUB\n", "line 10: type mismatch", "expects a PT record"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, parseErrs, _, err := transpile(tc.src)
			if len(parseErrs) > 0 || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("parse errors %v, error %v; want %q", parseErrs, err, tc.want)
			}
			_, err = vm.NewCompiler(nil).Compile(parser.New(lexer.New(tc.src)).ParseProgram())
			if err == nil || !strings.Contains(err.Error(), tc.vmWant) {
				t.Errorf("VM error %v; want %q", err, tc.vmWant)
			}
		})
	}
	for src, want := range map[string]string{
		"SUB S\nSHARED A(5)\nEND SUB\n":        "2:9: expected end of statement",
		typePT + "DIM P AS PT\nPRINT P.X(1)\n": "a field of a TYPE cannot be an array",
	} {
		if _, errs, _, _ := transpile(src); len(errs) == 0 || !strings.Contains(errs[0], want) {
			t.Errorf("%q: parse errors %v; want %q", src, errs, want)
		}
	}
}
