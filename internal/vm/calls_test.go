package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
	"github.com/andrewloable/go-basic/internal/semantic"
)

// runSource compiles and runs a BASIC program.  A panic is returned as an error.
func runSource(t *testing.T, src string) (out string, err error) {
	t.Helper()
	var buf strings.Builder
	defer func() {
		if r := recover(); r != nil {
			out, err = buf.String(), fmt.Errorf("panic: %v", r)
		}
	}()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return "", fmt.Errorf("parse errors: %s", strings.Join(errs, "; "))
	}
	table, _ := semantic.NewResolver(prog).Resolve()
	compiler := NewCompiler(table)
	chunk, err := compiler.Compile(prog)
	if err != nil {
		return "", err
	}
	machine := NewVM(chunk)
	machine.SetDataPool(compiler.DataPool())
	machine.SetOutput(&buf)
	err = machine.Run()
	return buf.String(), err
}

func TestCalls(t *testing.T) {
	deffn, err := os.ReadFile(filepath.Join("..", "..", "examples", "factorial_recursive.bas"))
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, src, want string // want: output with runs of blanks reduced to one
	}{
		{"vm_fact_suffix", `DECLARE FUNCTION FACT% (N%)
PRINT FACT%(5)
FUNCTION FACT% (N%)
IF N% <= 1 THEN
FACT% = 1
EXIT FUNCTION
END IF
FACT% = FACT%(N% - 1) * N%
END FUNCTION
`, "120"},
		{"vm_deffn_recursive", string(deffn), "6"},
		{"vm_exit_function", `PRINT 100 + F%(1); F%(5)
FUNCTION F% (N%)
F% = 7
IF N% = 1 THEN
EXIT FUNCTION
END IF
F% = 8
END FUNCTION
`, "107 8"},
		{"vm_exit_sub", `CALL S(1)
CALL S(2)
PRINT "end"
SUB S (N)
PRINT N
IF N = 1 THEN
EXIT SUB
END IF
PRINT "late"
END SUB
`, "1 2 late end"},
		{"vm_exit_def", `DEF FNA(X)
FNA = 1
IF X = 1 THEN
EXIT DEF
END IF
FNA = 2
END DEF
PRINT FNA(1); FNA(2)
`, "1 2"},
		{"vm_exit_sub_in_gosub", `CALL S
PRINT "end"
SUB S
X = 5
GOSUB inner
PRINT "not reached"
EXIT SUB
inner:
PRINT X
X = 6
EXIT SUB
RETURN
END SUB
`, "5 end"},
		{"vm_gosub_locals", `X = 1
CALL S
PRINT X
SUB S
X = 5
GOSUB inner
PRINT X
EXIT SUB
inner:
X = X + 1
RETURN
END SUB
`, "6 1"},
		{"vm_on_goto_in_function", `PRINT 100 + F(2)
FUNCTION F (N)
ON N GOTO one, two
one:
F = 1
EXIT FUNCTION
two:
F = 2
END FUNCTION
`, "102"},
		{"vm_local", `X = 1
CALL S
PRINT X
SUB S
X = 5
PRINT X
END SUB
`, "5 1"},
		{"vm_shared", `X = 1
CALL S
PRINT X
SUB S
SHARED X
X = 5
END SUB
`, "5"},
		{"vm_dim_shared", `DIM SHARED A(3)
DIM SHARED X
CALL S
PRINT A(2); X
SUB S
A(2) = 4
X = 9
END SUB
`, "4 9"},
		{"vm_static", `CALL S
CALL S
PRINT N
SUB S
STATIC N
N = N + 1
PRINT N
END SUB
`, "1 2 0"},
		{"vm_sub_static", `CALL S
CALL S
SUB S STATIC
N = N + 1
PRINT N
END SUB
`, "1 2"},
		{"vm_byref", `X = 1
CALL INC(X)
PRINT X
SUB INC (N)
N = N + 1
END SUB
`, "2"},
		{"vm_byref_element", `DIM A(3)
I = 2
A(2) = 5
CALL S(A(I), I)
PRINT A(2); A(3); I
SUB S (N, K)
K = 3
N = N + 1
END SUB
`, "6 0 3"},
		{"vm_byref_nested", `X = 1
CALL OUTER(X)
PRINT X
SUB OUTER (A)
CALL INNER(A)
END SUB
SUB INNER (B)
B = 42
END SUB
`, "42"},
		{"vm_byref_function", `X = 1
Y = F(X)
PRINT X; Y
FUNCTION F (N)
N = 3
F = 10
END FUNCTION
`, "3 10"},
		{"vm_byref_shared_alias", `X = 1
CALL S(X)
PRINT X
SUB S (N)
SHARED X
X = 7
END SUB
`, "7"},
		{"vm_by_value", `X = 1
CALL S((X))
CALL T(X)
PRINT X
SUB S (N)
N = 9
END SUB
SUB T (BYVAL N)
N = 9
END SUB
`, "1"},
		{"vm_array_param", `DIM A(3)
CALL FILL(A())
PRINT A(1); A(3)
SUB FILL (B())
FOR I = 1 TO 3
B(I) = I * 10
NEXT I
END SUB
`, "10 30"},
		{"vm_array_param_nested", `DIM A(3)
CALL OUTER(A())
PRINT A(1)
SUB OUTER (B())
CALL INNER(B(), 7)
END SUB
SUB INNER (C(), V)
C(1) = V
END SUB
`, "7"},
		{"vm_local_array", `DIM A(3)
A(1) = 1
CALL S
PRINT A(1)
SUB S
DIM A(5)
A(1) = 8
PRINT A(1); A(5)
END SUB
`, "8 0 1"},
		{"vm_recursive_for", `CALL S(2)
SUB S (N)
FOR I = 1 TO 2
PRINT N * 10 + I
IF N > 1 THEN
CALL S(N - 1)
END IF
NEXT I
END SUB
`, "21 11 12 22 11 12"},
		{"vm_deffn_sees_globals", `K = 10
DEF FNA(X) = X * K
X = 3
K = 5
PRINT FNA(2); X
`, "10 3"},
		{"vm_deffn_before_definition", `PRINT FNA(2)
DEF FNA(X) = X + 1
`, "3"},
		{"vm_deffn_nested_call", `DEF FNA(X) = X + 1
PRINT FNA(FNA(FNA(1)))
`, "4"},
		{"vm_function_no_params", `PRINT F% + 1
FUNCTION F%
F% = 4
END FUNCTION
`, "5"},
		{"vm_call_keeps_variable", `S = 3
CALL S
PRINT S
SUB S
END SUB
`, "3"},
		{"vm_read_local", `X = 1
CALL S
PRINT X
DATA 9
SUB S
READ X
PRINT X
END SUB
`, "9 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runSource(t, tt.src)
			if err != nil {
				t.Fatalf("error: %v (output %q)", err, out)
			}
			if got := strings.Join(strings.Fields(out), " "); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCallErrors(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"vm_infinite_recursion", "PRINT F(1)\nFUNCTION F (N)\nF = F(N + 1)\nEND FUNCTION\n", "out of stack space"},
		{"vm_infinite_deffn", "DEF FNA(X) = FNA(X)\nPRINT FNA(1)\n", "out of stack space"},
		{"vm_infinite_gosub", "again:\nGOSUB again\n", "out of stack space"},
		{"vm_argument_count", "CALL S(1)\nSUB S (A, B)\nEND SUB\n", "expects 2 argument(s)"},
		{"vm_array_expected", "CALL S(1)\nSUB S (A())\nEND SUB\n", "expects an array"},
		{"vm_undefined_sub", "CALL NOPE(1)\n", "undefined SUB/FUNCTION"},
		{"vm_declared_only", "DECLARE SUB S (A)\nCALL S(1)\n", "undefined SUB/FUNCTION"},
		{"vm_return_in_sub", "CALL S\nSUB S\nRETURN\nEND SUB\n", "RETURN without GOSUB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runSource(t, tt.src)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got output %q, error %v; want error with %q", out, err, tt.want)
			}
		})
	}
}
