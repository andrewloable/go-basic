package integration

import (
	"strings"
	"testing"
)

func TestBehaviourFix8(t *testing.T) {
	const typeAB = "TYPE A\nN AS LONG\nS AS STRING * 2\nEND TYPE\nTYPE B\nLO AS INTEGER\nHI AS INTEGER\nC AS STRING * 1\nEND TYPE\n"
	runBehaviour(t, []behaviourCase{
		// DEFINT and the like hold from their line on.
		{name: "deftype_str_before_sub", want: "5 ab", src: "DEFINT A-Z\nA = 5\nPRINT A\nCALL S(\"a\", \"b\")\nEND\nDEFSTR A-Z\nSUB S (X, Y)\nZ = X + Y\nPRINT Z\nEND SUB\n"},
		{name: "deftype_sng_before_sub", want: "3 2.6", src: "DEFINT A-Z\nA = 2.6\nPRINT A\nCALL S\nEND\nDEFSNG A-Z\nSUB S\nA = 2.6\nPRINT A\nEND SUB\n"},
		{name: "deftype_in_main", want: "2.6 3 2.6 3", src: "A = 2.6\nDEFINT A-Z\nB = 2.6\nPRINT A; B\nA = 2.6\nB = 2.6\nPRINT A; B\n"},
		{name: "deftype_in_main_suffix", want: "2.6 3 2.6 4", src: "A = 2.6\nDEFINT A-Z\nA% = 3\nB = 4\nPRINT A; A%; A!; B%\n"},
		{name: "deftype_in_sub", want: "2.6 3 2.6", src: "CALL S\nC = 2.6\nPRINT C\nSUB S\nA = 2.6\nDEFINT A-Z\nC = 2.6\nPRINT A; C\nEND SUB\nDEFINT A-Z\n"},
		{name: "deftype_three_parts", want: "3 2.6 xy 3", src: "DEFINT A-Z\nCALL S\nCALL T\nA = 2.6\nPRINT A\nDEFSNG A-Z\nSUB S\nA = 2.6\nPRINT 3; A\nEND SUB\nDEFSTR A-Z\nSUB T\nA = \"xy\"\nPRINT A\nEND SUB\nDEFLNG A-Z\n"},
		{name: "deftype_function", want: "xb 4 xb", src: "DECLARE FUNCTION F (N)\nDECLARE FUNCTION G! (N!)\nDEFINT A-Z\nPRINT F(\"x\"); G(2.5)\nB$ = F$(\"x\")\nPRINT B$\nEND\nDEFSTR A-Z\nFUNCTION F (N)\nF = N + \"b\"\nEND FUNCTION\nDEFSNG A-Z\nFUNCTION G (N)\nG = N + 1.5\nEND FUNCTION\nDEFINT A-Z\n"},
		{name: "deftype_array_param", want: "ab 2", src: "DIM W$(3)\nW$(1) = \"ab\"\nCALL S(W$(), 1.6)\nEND\nDEFSTR A-Z\nSUB S (A(), N AS INTEGER)\nPRINT A(N - 1); N\nEND SUB\nDEFSNG A-Z\n"},
		{name: "deftype_as_type", want: "3 2.5 7", src: "DIM SHARED A AS INTEGER, C(3) AS DOUBLE\nA = 3: C(1) = 2.5\nCALL S\nEND\nDEFSTR A-Z\nSUB S\nDIM B AS LONG\nB = 7\nPRINT A; C(1); B\nEND SUB\nDEFSNG A-Z\n"},
		{name: "deftype_shared", want: "5 6", src: "DEFINT A-Z\nDIM SHARED G(3), H\nG(1) = 5: H = 6\nCALL S\nEND\nDEFSNG X\nDEFINT A-W\nSUB S\nPRINT G(1); H\nEND SUB\nDEFSNG A-Z\n"},
		{name: "deftype_def_fn", want: "4 3", src: "DEFINT A-Z\nK = 2.6\nDEF FNA (X) = X + K\nPRINT FNA(1.2); K\nEND\nDEFSNG A-Z\nSUB S\nEND SUB\n"},
		{name: "deftype_fn_blank", want: "ab", src: "DEFSTR A-Z\nDEF FN A (X) = X + \"b\"\nPRINT FN A(\"a\")\nEND\nDEFSNG A-Z\nSUB S\nEND SUB\n"},
		{name: "deftype_record", want: "4 z", src: "TYPE T\nX AS INTEGER\nY AS STRING * 1\nEND TYPE\nDIM SHARED P AS T, Q(2) AS T\nP.X = 4: Q(1).Y = \"z\"\nCALL S\nEND\nDEFSTR A-Z\nSUB S\nPRINT P.X; Q(1).Y\nEND SUB\nDEFSNG A-Z\n"},
		{name: "deftype_const_label", want: "5 1 2", src: "CONST N = 5\nCALL S\nEND\nDEFSTR A-Z\nSUB S\nPRINT N;\nGOTO Skip\nPRINT 9\nSkip: GOSUB One\nON 1 GOSUB Two\nEXIT SUB\nOne: PRINT 1;\nRETURN\nTwo: PRINT 2\nRETURN\nEND SUB\nDEFSNG A-Z\n"},
		{name: "deftype_loop", want: "1 2 3", src: "DEFINT A-Z\nFOR I = 1 TO 3\nPRINT I;\nNEXT I\nEND\nDEFSNG A-Z\nSUB S\nEND SUB\n"},
		{name: "deftype_static_common", want: "1 2", src: "COMMON SHARED X\nCALL S: CALL S\nEND\nDEFINT A-Z\nSUB S\nSTATIC N\nN = N + 1.2\nPRINT N;\nEND SUB\nDEFSNG A-Z\n"},
		{name: "deftype_erase_bounds", want: "4 0", src: "DEFINT A-Z\nDIM A(4)\nA(2) = 1\nPRINT UBOUND(A);\nERASE A\nPRINT A(2)\nEND\nDEFSNG A-Z\nSUB S\nEND SUB\n"},
		{name: "deftype_field_as", vmSkip: vmNoFields, want: "ab", src: "DEFSTR A-Z\nOPEN \"r\" FOR RANDOM AS #1 LEN = 2\nFIELD #1, 2 AS N\nLSET N = \"ab\"\nPUT #1, 1\nPRINT N\nCLOSE\nEND\nDEFSNG A-Z\nSUB S\nEND SUB\n"},
		{name: "deftype_line_box", vmSkip: vmNoGraphics, want: "3 0", src: "DEFSTR A-Z\nSCREEN 13\nLINE (1, 1)-(5, 5), 3, BF\nPRINT POINT(3, 3);\nLINE (11, 11)-(15, 15), 3, B\nPRINT POINT(13, 13)\nEND\nDEFSNG A-Z\nSUB S\nEND SUB\n"},

		{name: "deftype_freefile", want: "2 x", src: "OPEN \"a.txt\" FOR OUTPUT AS FREEFILE\nPRINT #1, \"x\"\nPRINT FREEFILE;\nCLOSE\nN = 2\nOPEN \"a.txt\" FOR INPUT AS N\nINPUT #N, A$\nPRINT A$\nDEFSTR A-Z\n"},
		{name: "deftype_sleep_as_name", want: "5", src: "SLEEP = 5\nPRINT SLEEP\nDEFSTR A-Z\n"},
		{name: "deftype_result_suffix", want: "3 8", src: "PRINT F(2); G(7)\nFUNCTION F (N)\nF% = N + 1\nEND FUNCTION\nFUNCTION G (N)\nG# = N\nG& = G + 1\nEND FUNCTION\nDEFSTR A-Z\n"},
		{name: "deftype_static_open_array", want: "1 2", src: "CALL S\nCALL S\nSUB S\nSTATIC A() AS INTEGER\nDIM A(20)\nA(15) = A(15) + 1\nPRINT A(15)\nEND SUB\nDEFSTR A-Z\n"},

		// LSET between records of different TYPEs copies the bytes.
		{name: "lset_records", vmSkip: vmNoFields, want: "2 1 x", src: typeAB + "DIM P AS A, Q AS B\nP.N = 65538: P.S = \"xy\"\nLSET Q = P\nPRINT Q.LO; Q.HI; Q.C\n"},
		{name: "lset_records_shorter", vmSkip: vmNoFields, want: "65538 zy", src: typeAB + "DIM P(2) AS A, Q AS B\nP(1).N = 7: P(1).S = \"xy\"\nQ.LO = 2: Q.HI = 1: Q.C = \"z\"\nCALL S(P(1), Q)\nPRINT P(1).N; P(1).S\nSUB S(X AS A, Y AS B)\nLSET X = Y\nEND SUB\n"},
		{name: "lset_same_type", vmSkip: vmNoFields, want: "7", src: typeAB + "DIM P AS A, Q AS A\nP.N = 7\nLSET Q = P\nPRINT Q.N\n"},

		// Valid syntax.
		{name: "dim_open_array", want: "3 5", src: "DIM SHARED G() AS INTEGER\nREDIM G(12) AS INTEGER\nG(11) = 2.6\nCALL S\nPRINT G(1)\nSUB S\nPRINT G(11);\nG(1) = 5\nEND SUB\n"},
		{name: "dim_open_array_list", want: "3 a 9 7", src: "DIM SHARED X, G() AS INTEGER, H$(), Y(3)\nX = 9: Y(3) = 7\nREDIM G(12) AS INTEGER, H$(20)\nG(11) = 2.6: H$(20) = \"a\"\nCALL S\nSUB S\nPRINT G(11); H$(20); X; Y(3)\nEND SUB\n"},
		{name: "dim_open_array_local", want: "3 0", src: "DIM A(15)\nCALL S\nPRINT A(15)\nSUB S\nDIM A() AS INTEGER\nREDIM A(15) AS INTEGER\nA(15) = 2.6\nPRINT A(15);\nEND SUB\n"},
		{name: "screen_no_mode", want: "ok", src: "SCREEN , , 0, 0\nSCREEN 0, , 0, 0\nSCREEN , 1\nPRINT \"ok\"\n"},
		{name: "common_block_name", want: "5 6", src: "COMMON SHARED /BLK/ A, B()\nDIM B(3)\nA = 5: B(1) = 6\nCALL S\nSUB S\nPRINT A; B(1)\nEND SUB\n"},
		{name: "byte_order_mark", want: "1", src: "\uFEFFPRINT 1\n"},

		{name: "const_of_const", want: "7 A", src: "CONST A = 5, B = A + 2, C$ = CHR$(60 + A)\nPRINT B; C$\n"},
	})
}

// Each of these programs gave an error of the Go compiler, or none at all.
func TestErrorsFix8(t *testing.T) {
	const typeAV = "TYPE A\nN AS LONG\nEND TYPE\nTYPE V\nS AS STRING\nEND TYPE\nDIM P AS A, Q AS V\n"
	for src, want := range map[string]string{
		"PRINT 1\nSHELL 5\n":                                                     "2:7: type mismatch",
		"CALL S\nSUB S\nEND SUB\nSUB S\nEND SUB\n":                               "4:1: duplicate definition: S is a SUB",
		"PRINT F(1)\nFUNCTION F(X)\nEND FUNCTION\nFUNCTION F(X)\nEND FUNCTION\n": "4:1: duplicate definition: F is a FUNCTION",
		"DEF FNA(X) = X\nDEF FNA(X) = X + 1\nPRINT FNA(1)\n":                     "2:1: duplicate definition: FNA is a DEF FN",
		"SUB S(A, A)\nEND SUB\n":                                                 "1:10: duplicate definition: A is twice a parameter of S",
		"SUB S(A(), A())\nEND SUB\n":                                             "1:12: duplicate definition: A is twice a parameter of S",
		"PRINT FNX(3)\n":                                                         "1:7: undefined function FNX",
		"PRINT FN X(3)\n":                                                        "1:7: undefined function FNX",
		"DATE$ = 5\n":                                                            "1:1: type mismatch",
		"TIME$ = 5\n":                                                            "1:1: type mismatch",
		"X = 2\nCONST C = X + 1\n":                                               "2:11: the value is not a constant expression: X is no constant",
		"CONST C = ABS(X)\n":                                                     "1:15: the value is not a constant expression: X is no constant",
		"Doit: Doit\nSUB Doit\nEND SUB\n":                                        "1:1: duplicate definition: Doit followed by a colon is a label",
		"SUB Doit\nEND SUB\nDoit: Doit\n":                                        "3:1: duplicate definition: Doit followed by a colon is a label",
		typeAV + "LSET P = Q\n":                                                  "LSET: field S of TYPE V has no fixed length",
		typeAV + "LSET P = 5\n":                                                  "8:10: type mismatch",
		typeAV + "RSET P = Q\n":                                                  "8:10: type mismatch",
		"DEFSTR A-Z\nA = 5\nEND\nDEFSNG A-Z\nSUB S\nEND SUB\n":                   "2:1: type mismatch",
	} {
		_, parseErrs, semErrs, err := transpile(src)
		errs := append(parseErrs, semErrs...)
		if err != nil && len(errs) == 0 {
			errs = append(errs, err.Error())
		}
		if len(errs) != 1 || !strings.Contains(errs[0], want) {
			t.Errorf("%q: got %q, want %q", src, errs, want)
		}
	}
}
