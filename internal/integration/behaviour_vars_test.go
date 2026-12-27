package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBehaviourArrays(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "dim_2d", want: "7", src: "DIM G(3,3)\nG(1,2) = 7\nPRINT G(1,2)\n"},
		{name: "dim_3d", want: "5", src: "DIM C(2,2,2)\nC(1,2,1) = 5\nPRINT C(1,2,1)\n"},
		{name: "dim_as_integer", want: "6", src: "DIM A(3) AS INTEGER\nA(1) = 5\nX = A(1) + 1\nPRINT X\n"},
		{name: "dim_as_string", want: "a", src: "DIM S(2) AS STRING\nS(1) = \"a\"\nPRINT S(1)\n"},
		{name: "dim_as_type", vmSkip: vmNoRecordArrays, want: "4", src: "TYPE PT\nX AS INTEGER\nEND TYPE\nDIM P(2) AS PT\nP(2).X = 4\nP(1) = P(2)\nPRINT P(1).X\n"},
		{name: "dim_2d_in_sub", want: "8", src: "CALL S\nSUB S\nDIM G(2,3)\nG(2,3) = 8\nPRINT G(2,3)\nEND SUB\n"},
		{name: "dim_2d_param", want: "9 2", src: "DIM G(2,2) AS INTEGER\nCALL S(G())\nPRINT G(1,2); G(2,2)\nSUB S(M() AS INTEGER)\nM(1,2) = 9\nX = 2.4\nM(2,2) = X\nEND SUB\n"},
		{name: "dim_shared_as_integer_2d", want: "3 2", src: "DIM SHARED G(2,2) AS INTEGER\nX = 2.5\nG(1,1) = X\nCALL S\nSUB S\nG(2,2) = 2\nPRINT G(1,1) + 1; G(2,2)\nEND SUB\n"},
		{name: "read_as_integer", want: "12 x", src: "DIM A(2) AS INTEGER, S AS STRING, N AS INTEGER\nREAD A(1), S, N\nN = N + A(1)\nPRINT N; S\nDATA 5, x, 7\n"},
		{name: "redim_2d", want: "4 0", src: "DIM G(1,1)\nG(1,1) = 3\nREDIM G(2,2)\nG(2,2) = 4\nPRINT G(2,2); G(1,1)\n"},
		{name: "redim_2d_only", want: "4", src: "REDIM G(2,2)\nG(2,2) = 4\nPRINT G(2,2)\n"},
		{name: "redim_keeps_type", want: "4", src: "DIM A(2) AS INTEGER\nREDIM A(5)\nA(5) = 4\nPRINT A(5)\n"},
		{name: "select_mixed_types", want: "else", src: "N% = 2\nX = 3\nSELECT CASE N%\nCASE X\nPRINT \"x\"\nCASE ELSE\nPRINT \"else\"\nEND SELECT\n"},
		{name: "select_mixed_range", want: "range is half const", src: "N% = 2: X = 1.5: Y# = 2.5\nSELECT CASE N%\nCASE X TO Y#\nPRINT \"range\"\nEND SELECT\n" +
			"SELECT CASE N%\nCASE IS > X\nPRINT \"is\"\nEND SELECT\nSELECT CASE Y#\nCASE N% + .5\nPRINT \"half\"\nEND SELECT\n" +
			"SELECT CASE 1.5\nCASE N%\nPRINT \"no\"\nCASE X\nPRINT \"const\"\nEND SELECT\n"},
		{name: "select_is_equal", want: "eq ne", src: "X = 5\nSELECT CASE X\nCASE IS = 5\nPRINT \"eq\"\nEND SELECT\nSELECT CASE X\nCASE IS <> 4\nPRINT \"ne\"\nEND SELECT\n"},
	})
}

func TestBehaviourSprites(t *testing.T) {
	const src = "SCREEN 9\nPSET (1,1), 3\nPSET (2,2), 14\nDIM A%(100)\nGET (0,0)-(3,3), A%\nPUT (20,20), A%, PSET\nPRINT POINT(21,21); POINT(22,22); POINT(20,21)"
	for _, suffix := range []string{"%", "&", "!", "#"} {
		runBehaviour(t, []behaviourCase{{name: "sprite" + suffix, vmSkip: vmNoGraphics, src: strings.ReplaceAll(src, "%", suffix), want: "3 14 0"}})
	}
	runBehaviour(t, []behaviourCase{
		{name: "sprite_part", vmSkip: vmNoGraphics, want: "3 5 4 4", src: "SCREEN 9\nPSET (1,1), 3\nPSET (11,11), 5\nDIM A%(100)\n" +
			"GET (10,10)-(13,13), A%(50)\nGET (0,0)-(3,3), A%(0)\nPUT (20,20), A%(0), PSET\nPUT (30,30), A%(50), PSET\n" +
			"PRINT POINT(21,21); POINT(31,31); A%(0); A%(1)\n"},
	})
}

func TestBehaviourImplicitVars(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "read_only", src: "PRINT Z\n", want: "0"},
		{name: "select_else_var", want: "9", src: "X = 1\nSELECT CASE X\nCASE 2\nPRINT \"two\"\nCASE ELSE\nY = 9\nEND SELECT\nPRINT Y\n"},
		{name: "elseif_var", want: "ok", src: "IF P THEN\nPRINT 1\nELSEIF Q = 0 THEN\nPRINT \"ok\"\nEND IF\n"},
		{name: "for_bounds", want: "0", src: "FOR I = A TO B\nPRINT I\nNEXT I\n"},
		{name: "graphics_vars", vmSkip: vmNoGraphics, want: "3", src: "SCREEN 9\nPSET (C + 1, R + 1), 3\nPRINT POINT(1,1)\n"},
		{name: "deffn_global", want: "6", src: "K = 3\nDEF FNA(X) = X * K\nPRINT FNA(2)\n"},
		{name: "deffn_param_type", want: "7 2.5", src: "X% = 7\nDEF FNA(X) = X + Y\nPRINT X%; FNA(2.5)\n"},
		{name: "deffn_typed_global", want: "5 3", src: "DIM K AS INTEGER, V(3) AS INTEGER\nK = 2: V(1) = 3\nDEF FNA(X) = X * K + V(1)\nPRINT FNA(1); V(1)\n"},
		{name: "deffn_block_global", want: "10 1", src: "K = 5\nDEF FNB(X)\nLOCAL T\nT = X * K\nN = N + 1\nFNB = T\nEND DEF\nT = 1\nPRINT FNB(2); T * N\n"},
		{name: "deffn_global_not_in_sub", want: "0 6", src: "K = 3\nDEF FNA(X) = X * K\nCALL S\nPRINT FNA(2)\nSUB S\nPRINT K\nK = 9\nEND SUB\n"},
		{name: "implicit_array", want: "4", src: "A(3) = 4\nPRINT A(3)\n"},
		{name: "implicit_array_2d", want: "4 0", src: "A%(3,10) = 4\nPRINT A%(3,10); B(10,10)\n"},
		{name: "implicit_array_in_sub", want: "2 0", src: "CALL S\nPRINT A(1)\nSUB S\nA(1) = 2\nPRINT A(1)\nEND SUB\n"},
		{name: "implicit_array_shared", want: "2", src: "A(1) = 2\nCALL S\nSUB S\nSHARED A()\nPRINT A(1)\nEND SUB\n"},
		{name: "implicit_array_gosub", want: "3", src: "GOSUB F\nPRINT A(2)\nEND\nF:\nA(2) = 3\nRETURN\n"},
		{name: "redim_only", want: "2", src: "REDIM A(3)\nA(1) = 2\nPRINT A(1)\n"},
		{name: "incr_undeclared", want: "2", src: "INCR Z%, 2\nPRINT Z%\n"},
		{name: "sub_read_only", want: "0", src: "Z = 4\nCALL S\nSUB S\nPRINT Z\nEND SUB\n"},
		{name: "function_read_only", want: "1", src: "PRINT F(1)\nFUNCTION F(X)\nF = X + Z\nEND FUNCTION\n"},
		{name: "shared_only_where_named", want: "0 5", src: "X = 5\nCALL T\nCALL S\nSUB S\nSHARED X\nPRINT X\nEND SUB\nSUB T\nPRINT X\nX = 7\nEND SUB\n"},
		{name: "shared_as_string", want: "abc", src: "DIM S AS STRING\nS = \"ab\"\nCALL P\nSUB P\nSHARED S\nPRINT S + \"c\"\nEND SUB\n"},
		{name: "param_as_integer", want: "4.5 3", src: "Z = 1.5\nCALL S(3, Z)\nSUB S(N AS INTEGER, Z)\nPRINT N + Z\nN = N\nPRINT N\nEND SUB\n"},
		{name: "string_default", want: "empty", src: "IF Q$ = \"\" THEN PRINT \"empty\"\n"},
		{name: "goto_over_use", want: "0", src: "GOTO L\nY = 1\nL:\nPRINT Y + W\n"},
		{name: "const_string", want: "x!", src: "CONST A = \"x\"\nPRINT A + \"!\"\n"},
		{name: "const_string_in_sub", want: "x!", src: "CALL S\nSUB S\nCONST A = \"x\"\nPRINT A + \"!\"\nEND SUB\n"},
		{name: "const_in_block", want: "3", src: "IF X = 0 THEN\nCONST A = 3\nEND IF\nPRINT A\n"},
	})
}

func TestBehaviourArrayName(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "scalar_and_array", want: "1 5", src: "A = 1\nDIM A(10)\nA(2) = 5\nPRINT A; A(2)\n"},
		{name: "scalar_and_array_sub", want: "1 5", src: "CALL S\nSUB S\nA = 1\nDIM A(10)\nA(2) = 5\nPRINT A; A(2)\nEND SUB\n"},
		{name: "scalar_and_array_shared", want: "1 5", src: "DIM SHARED A(3)\nA = 1\nCALL S\nPRINT A; A(2)\nSUB S\nA(2) = 5\nEND SUB\n"},
		{name: "scalar_and_array_param", want: "1 6 2", src: "A = 1\nDIM A(3), B(3)\nB(2) = 2\nCALL S(A())\nPRINT A; A(2)\nCALL T(B())\n" +
			"SUB S(X())\nX(2) = 6\nEND SUB\nSUB T(A())\nPRINT A(2)\nEND SUB\n"},
		{name: "scalar_and_array_redim_read", want: "1 8", src: "A = 1\nREDIM A(3)\nERASE A\nREDIM A(4)\nREAD A(4)\nPRINT A; A(4)\nDATA 8\n"},
		{name: "scalar_and_array_shared_stmt", want: "1 5 1", src: "A = 1\nDIM A(3)\nA(2) = 5\nCALL S\nCALL T\nSUB S\nSHARED A, A()\nPRINT A; A(2)\nEND SUB\nSUB T\nSHARED A\nPRINT A\nEND SUB\n"},
		{name: "scalar_and_array_fn", want: "7", src: "A = 2\nDIM A(3)\nA(1) = 5\nDEF FNA(X) = A + A(X)\nPRINT FNA(1)\n"},
		{name: "function_name_is_no_array", want: "4", src: "PRINT F(3)\nFUNCTION F(N)\nF = N + 1\nEND FUNCTION\n"},
	})
}

func TestArraysProgram(t *testing.T) {
	src, err := os.ReadFile(filepath.Join(testdataDir(t), "arrays.bas"))
	if err != nil {
		t.Fatal(err)
	}
	const want = "Squares: 1491625364964 81100 Multiplication table: 123 246 369"
	if got := strings.ReplaceAll(norm(runBasic(t, string(src), "")), " ", ""); got != strings.ReplaceAll(want, " ", "") {
		t.Errorf("got %q, want %q (spaces ignored)", got, want)
	}
}
