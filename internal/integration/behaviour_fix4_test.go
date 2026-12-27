package integration

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
	"github.com/andrewloable/go-basic/internal/vm"
)

const fix4Type = "TYPE T\nF AS STRING * 5\nN AS INTEGER\nEND TYPE\n"

// Names, constants, conversions and STRING * n fields.
func TestBehaviourFix4(t *testing.T) {
	const write = "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT #1, \"2.7,3.5,-1.5,2.5\"\nCLOSE\nOPEN \"t.txt\" FOR INPUT AS #1\n"
	runBehaviour(t, []behaviourCase{
		{name: "input_file_rounds", want: "3 4 -2 2", src: fix4Type + "DIM P AS T\n" + write + `INPUT #1, A%, B&, P.N
CALL S(C%)
PRINT A%; B&; P.N; C%
SUB S(X%)
INPUT #1, X%
END SUB
`},
		{name: "shared_suffix_of_as_type", want: "6 6 8", src: `DIM N AS INTEGER, A(3) AS INTEGER, B(3) AS LONG
N = 5: A(1) = 5: B(1) = 7
CALL S
PRINT N; A(1); B(1)
SUB S
SHARED N%, A%(), B&
N% = N% + 1
A%(1) = A%(1) + 1
B&(1) = B&(1) + 1
END SUB
`},
		{name: "bounds_suffix_of_as_type", want: "5 1 5 1 4 5", src: `DIM A(1 TO 5) AS INTEGER
A(2) = 4
PRINT UBOUND(A%); LBOUND(A%);
CALL S(A%)
SUB S(B() AS INTEGER)
PRINT UBOUND(B%); LBOUND(B%); B%(2); UBOUND(B%, 1)
END SUB
`},
		{name: "erase_suffix_of_as_type", want: "0", src: `DIM A(5) AS INTEGER
A(1) = 3
ERASE A%
REDIM A(5) AS INTEGER
PRINT A(1)
`},
		{name: "scalar_beside_typed_array", want: "7 1", src: `DIM A(5) AS INTEGER
A(1) = 1: A% = 7
PRINT A%; A(1)
`},
		{name: "const_suffix", want: "5 5 10 10 s 3.5", src: `CONST MX% = 5, N = 10, K$ = "s", D# = 3.5
PRINT MX; MX%; N%; N&; K; D
`},
		{name: "const_in_procedures", want: "10 10 6 6 9 3 3 4 10", src: `CONST N = 10
CALL S
CALL P(9)
CALL D
CALL A
PRINT N
SUB S
CONST M% = 6
PRINT N; N%; M; M%
END SUB
SUB P(N%)
PRINT N%
END SUB
SUB D
DIM N AS INTEGER
N = 3
PRINT N; N%
END SUB
SUB A
STATIC N
N = N + 4
PRINT N
END SUB
`},
		{name: "const_and_array", want: "2 5", src: "CONST A = 5\nDIM A%(3)\nA%(1) = 2\nPRINT A%(1); A%\n"},
		{name: "same_variable_twice", want: "3 3 3 3", src: `A% = 1: B = 1
CALL S(A%, A%)
CALL S(B, B)
PRINT A%; B;
C% = 1
D = F(C%, C%)
PRINT C%; D
SUB S(X, Y)
X = 2
Y = Y + 1
END SUB
FUNCTION F(X, Y)
X = 2
Y = Y + 1
F = X
END FUNCTION
`},
		{name: "dotted_names", want: "1 2 3 4 5 6 7 8", src: `x.pct = 1: x% = 2
n = 2
DIM a(n TO 5)
a = 3: a(2) = 4: a.lower = 5: a.arr = 6
x.pct.dot = 7: x.type = 8
PRINT x.pct; x%; a; a(2); a.lower; a.arr; x.pct.dot; x.type
`},
		{name: "next_names", want: "4 4", src: `DIM I AS INTEGER
FOR I = 1 TO 2: FOR J! = 1 TO 2: A = A + 1: NEXT J, I%
FOR I = 1 TO 2: FOR J = 1 TO 2: B = B + 1: NEXT: NEXT I
PRINT A; B
`},
		{name: "fixed_field", exact: true, want: "[     ][     ]\n[abcde]\n[ab   ][zz   ]\n[xyzxy] 5 \n[long ]\n", src: fix4Type + `DIM P AS T, R(1 TO 2) AS T
PRINT "["; P.F; "]["; R(2).F; "]"
P.F = "abcdefgh"
PRINT "["; P.F; "]"
P.F = "ab": R(1).F = "zz"
PRINT "["; P.F; "]["; R(1).F; "]"
READ P.F
PRINT "["; P.F; "]"; LEN(P.F)
CALL S(P.F)
PRINT "["; P.F; "]"
DATA xyzxyz
SUB S(A$)
A$ = "long"
END SUB
`},
		{name: "fixed_argument_in_conditions", exact: true, want: "[lon][lon][lon][lon][lo]\n", src: `DIM A AS STRING * 3, B(2) AS STRING * 2
IF F(A) THEN PRINT "["; A; "]";
A = "": WHILE F(A) AND K < 1: K = K + 1: PRINT "["; A; "]";: WEND
A = "": SELECT CASE F(A)
CASE 1: PRINT "["; A; "]";
END SELECT
A = "": FOR I = F(A) TO 1: PRINT "["; A; "]";: NEXT
IF F(B(1)) THEN PRINT "["; B(1); "]"
FUNCTION F(X$)
X$ = "longer"
F = 1
END FUNCTION
`},
		{name: "ctrl_z", want: "a", src: "PRINT \"a\"\n\x1agarbage (((\n"},
		{name: "ctrl_z_after_data", want: "5", src: "READ A$\nPRINT A$\nDATA 5\x1a"},
		{name: "parameter_hides_const", want: "9 1 5", src: `CONST N = 5
CALL S(9)
PRINT N
SUB S(N)
PRINT N;
N = 1
PRINT N;
END SUB
`},
		{name: "shared_and_parameter", want: "12 3 abc", src: `DIM A(3), S AS STRING
G = 1: A(1) = 1: S = "a"
CALL P(G, A(1), S)
PRINT G; A(1); S
SUB P(X, Y, Z$)
SHARED G, A(), S AS STRING
X = 2: G = G + 10
Y = 2: A(1) = A(1) + 1
Z$ = Z$ + "b": S = S + "c"
END SUB
`},
		{name: "reference_through_calls", want: "33", src: `CALL A
SUB A
V = 1
CALL B(V, V)
PRINT V
END SUB
SUB B(X, Y)
X = X + 1
CALL C(Y)
END SUB
SUB C(Z)
Z = Z + 1
GOSUB add
EXIT SUB
add: Z = Z + 30
RETURN
END SUB
`},
	})
}

// A NUL byte cannot be in the environment, so these do not use vmExec.
func TestFix4NulByte(t *testing.T) {
	src := "PRINT 1 ' a \x00 b\nREM c \x00 d\nPRINT\x00 2\n"
	if got := norm(runBasic(t, src, "")); got != "1 2" {
		t.Errorf("got %q, want %q", got, "1 2")
	}
	if got, err := vmRun(src, ""); err != nil || norm(got) != "1 2" {
		t.Errorf("VM: got %q, error %v", got, err)
	}
}

func TestFix4Overflow(t *testing.T) {
	for name, row := range map[string][2]string{
		"integer": {"40000", "INPUT #1, A%"},
		"long":    {"3E9", "INPUT #1, A&"},
	} {
		t.Run(name, func(t *testing.T) {
			src := "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT #1, \"" + row[0] + "\"\nCLOSE\nOPEN \"t.txt\" FOR INPUT AS #1\n" + row[1] + "\nPRINT \"finished\"\n"
			runFatal(t, src, "Error 6: Overflow", "finished")
			if out, err := vmExec(t, src, ""); err == nil || !strings.Contains(strings.ToLower(err.Error()), "overflow") {
				t.Errorf("VM: output %q, error %v; want an overflow", out, err)
			}
		})
	}
	t.Run("const", func(t *testing.T) {
		src := "CONST A% = 40000\nPRINT A%\n"
		runFatal(t, src, "Error 6: Overflow", "40000")
		if out, err := vmRun(src, ""); err == nil {
			t.Errorf("VM: output %q, want an error", out)
		}
	})
	// The VM does not allow LINE INPUT # into a number.
	t.Run("line_input", func(t *testing.T) {
		src := "OPEN \"t.txt\" FOR OUTPUT AS #1\nPRINT #1, \"2.7\"\nPRINT #1, \"40000\"\nCLOSE\nOPEN \"t.txt\" FOR INPUT AS #1\n" +
			"LINE INPUT #1, A%\nIF A% <> 3 THEN PRINT \"wrong\"; A%\nLINE INPUT #1, A%\nPRINT \"wrong\"\n"
		runFatal(t, src, "Error 6: Overflow", "wrong")
	})
}

func TestFix4NextErrors(t *testing.T) {
	for src, want := range map[string]string{
		"FOR I = 1 TO 2\nFOR J = 1 TO 2\nNEXT I, J\n": "3:6: NEXT without FOR",
		"FOR I = 1 TO 2\nNEXT J\n":                    "2:6: NEXT without FOR",
		"FOR I% = 1 TO 2\nNEXT I\n":                   "2:6: NEXT without FOR",
		"FOR I = 1 TO 2\nNEXT I, J\n":                 "NEXT without FOR",
	} {
		_, errs, _, _ := transpile(src)
		if len(errs) == 0 || !strings.Contains(errs[0], want) {
			t.Errorf("%q: errors %q, want %q", src, errs, want)
		}
	}
}

func TestFix4TypeMismatch(t *testing.T) {
	for _, tc := range []struct{ name, src, line string }{
		{"swap_numbers", "PRINT 1\nSWAP A%, B!\n", "2"},
		{"swap_string", "SWAP A$, B\n", "1"},
		{"swap_field", fix4Type + "DIM P AS T\nSWAP P.N, B\n", "6"},
		{"swap_record", fix4Type + "DIM P AS T\nSWAP P, B\n", "6"},
		{"array_argument", "DIM A(5) AS INTEGER\nCALL S(A())\nSUB S(B())\nB(1) = 2\nEND SUB\n", "2"},
		{"array_argument_string", "SUB S(B$())\nB$(1) = \"a\"\nEND SUB\nDIM A(5)\nCALL S(A())\n", "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, parseErrs, _, err := transpile(tc.src)
			if want := "line " + tc.line + ": type mismatch"; len(parseErrs) > 0 || err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("parse errors %v, error %v; want %q", parseErrs, err, want)
			}
			_, err = vm.NewCompiler(nil).Compile(parser.New(lexer.New(tc.src)).ParseProgram())
			if err == nil || !strings.Contains(err.Error(), "type mismatch") || !strings.Contains(err.Error(), "at line "+tc.line) {
				t.Errorf("VM error %v; want a type mismatch at line %s", err, tc.line)
			}
		})
	}
}
