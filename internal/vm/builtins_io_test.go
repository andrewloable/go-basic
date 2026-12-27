package vm

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
)

// runInput compiles and runs a program that reads input from the keyboard.
func runInput(t *testing.T, src, input string) (string, *VM, error) {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return "", nil, fmt.Errorf("parse errors: %s", strings.Join(errs, "; "))
	}
	compiler := NewCompiler(nil)
	chunk, err := compiler.Compile(prog)
	if err != nil {
		return "", nil, err
	}
	var buf strings.Builder
	machine := NewVM(chunk)
	machine.SetDataPool(compiler.DataPool())
	machine.SetOutput(&buf)
	machine.SetInput(strings.NewReader(input))
	err = machine.Run()
	return buf.String(), machine, err
}

type vmCase struct{ name, src, input, want string } // want: runs of blanks reduced to one

func runCases(t *testing.T, cases []vmCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := runInput(t, tt.src, tt.input)
			if err != nil {
				t.Fatalf("error: %v (output %q)", err, out)
			}
			if got := strings.Join(strings.Fields(out), " "); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBuiltinsAndInput(t *testing.T) {
	file := filepath.ToSlash(filepath.Join(t.TempDir(), "f.txt"))
	runCases(t, []vmCase{
		{"vm_mid_two_args", `PRINT MID$("hello", 2)`, "", "ello"},
		{"vm_rnd_ident", "RANDOMIZE 1\nFOR I = 1 TO 10\nX = RND\nIF X <> 0 THEN N = N + 1\nNEXT I\nPRINT N > 0\n", "", "-1"},
		{"vm_rnd_empty_parens", "X = RND()\nPRINT X >= 0 AND X < 1\n", "", "-1"},
		{"vm_string_fn", `PRINT STRING$(3, "x"); STRING$(2, 65)`, "", "xxxAA"},
		{"vm_instr", `PRINT INSTR("abcabc", "c"); INSTR(4, "abcabc", "c")`, "", "3 6"},
		{"vm_bare_names", "PRINT LEN(DATE$); LEN(TIME$); TIMER > 0; ERR; ERL\n", "", "10 8 -1 0 0"},
		{"vm_environ_peek_fre", "PRINT LEN(ENVIRON$(\"GO_BASIC_NOT_SET\")); PEEK(1); FRE(0) >= 0; POINT(1, 1)\n", "", "0 0 -1 0"},
		{"vm_builtin_by_ref", "CALL S(RND)\nSUB S (X)\nX = 5\nPRINT X\nEND SUB\n", "", "5"},
		{"vm_print_using", `PRINT USING "##.## !"; 3.14159; "abc"`, "", "3.14 a"},

		{"vm_input", "INPUT A, B\nPRINT A + B\n", "5,6\n", "? 11"},
		{"vm_input_types", "INPUT \"name\"; N$, A%\nPRINT N$; A%\n", "\"a, b\", 2.6\n", "name? a, b 3"},
		{"vm_input_twice", "INPUT A\nINPUT B\nPRINT A; B\n", "1\n2", "? ? 1 2"},
		{"vm_input_array", "DIM A(3)\nINPUT I, A(I)\nPRINT A(2)\n", "2,7\n", "? 7"},
		{"vm_input_redo", "INPUT A, B\nPRINT A; B\n", "1\nx,2\n3,4\n", "? ?Redo from start ? ?Redo from start ? 3 4"},
		{"vm_input_local", "CALL S\nPRINT A\nSUB S\nINPUT A\nPRINT A\nEND SUB\n", "3\n", "? 3 0"},
		{"vm_input_comma_prompt", "INPUT \"N\", A\nPRINT A\n", "1d3\n", "N 1000"},
		{"vm_line_input", "LINE INPUT \"? \"; A$\nPRINT \"[\"; A$; \"]\"\n", "a, \"b\"\n", `? [a, "b"]`},

		{"vm_incr_array", "DIM A(2)\nINCR A(1)\nPRINT A(1)\n", "", "1"},
		{"vm_decr_array", "DIM A(2)\nDECR A(1), 3\nPRINT A(1)\n", "", "-3"},
		{"vm_incr_index_once", "DIM A(3)\nINCR A(F(1))\nPRINT N; A(1)\nFUNCTION F (X)\nSHARED N\nN = N + 1\nF = X\nEND FUNCTION\n", "", "1 1"},
		{"vm_read_array", "DIM A(2)\nREAD A(1), A(2)\nPRINT A(1); A(2)\nDATA 4, 5\n", "", "4 5"},
		{"vm_read_types", "READ A$, B\nPRINT A$; \"|\"; B\nDATA 12, \"34\"\n", "", "12| 34"},
		{"vm_swap_index", "DIM A(3)\nI = 1\nA(1) = 3\nSWAP I, A(I)\nPRINT I; A(1); A(3)\n", "", "3 1 0"},
		{"vm_exit_loop", "DO\nFOR I = 1 TO 3\nN = N + 1\nEXIT LOOP\nNEXT I\nLOOP\nPRINT N\n", "", "1"},

		{"vm_file", `OPEN "` + file + `" FOR OUTPUT AS #1
PRINT #1, "first line"
PRINT #1, "a"; 1;
PRINT #1, "b"
WRITE #1, "x,y", 2, 3.5
CLOSE #1
OPEN "` + file + `" FOR INPUT AS #1
PRINT EOF(1); LOF(1) > 0
LINE INPUT #1, L$
PRINT L$
LINE INPUT #1, L$
PRINT L$
DIM V(2)
INPUT #1, A$, V(1), B
PRINT A$; V(1); B; EOF(1)
CLOSE
OPEN "` + file + `" FOR APPEND AS #2
PRINT #2, "end"
CLOSE #2, #3
OPEN "` + file + `" FOR INPUT AS #1
WHILE NOT EOF(1)
LINE INPUT #1, L$
N = N + 1
WEND
PRINT N; L$
`, "", "0 -1 first line a 1 b x,y 2 3.5 -1 4 end"},
	})
}

func TestUnsupportedAndErrors(t *testing.T) {
	file := filepath.ToSlash(filepath.Join(t.TempDir(), "f.txt"))
	tests := []struct{ name, src, want string }{
		{"vm_unsupported", "PRINT 1\nFIELD #1, 4 AS A$\n", "statement FIELD is not supported by the VM at line 2"},
		{"vm_on_error", "ON ERROR GOTO h\nh:\n", "statement ON ERROR GOTO is not supported"},
		{"vm_get", "GET #1, 1\n", "statement GET is not supported"},
		{"vm_mid_one_arg", `PRINT MID$("a")`, "MID$ expects 2 to 3 argument(s), got 1 at line 1"},
		{"vm_len_no_arg", "PRINT LEN()", "LEN expects 1 argument(s), got 0"},
		{"vm_input_past_end", "INPUT A\n", "Error 62: Input past end of file in line 1"},
		{"vm_file_past_end", "OPEN \"" + file + "\" FOR OUTPUT AS #1\nCLOSE #1\nOPEN \"" + file + "\" FOR INPUT AS #1\nINPUT #1, A\n", "Error 62: Input past end of file in line 4"},
		{"vm_file_not_open", "PRINT #1, 5\n", "Error 52: Bad file number in line 1"},
		{"vm_dim_negative", "DIM A(-5)\n", "Error 9: Subscript out of range in line 1"},
		{"vm_dim_huge", "DIM A(1000000, 1000000)\n", "Error 7: Out of memory in line 1"},
		{"vm_incr_constant", "INCR 5\n", "INCR requires a variable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, _, err := runInput(t, tt.src, "")
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got output %q, error %v; want error with %q", out, err, tt.want)
			}
		})
	}
}

// Run must turn a panic into an error with the line number.
func TestRunRecovers(t *testing.T) {
	machine := NewVM(makeChunk(nil, []Instruction{{Op: OpNop}, {Op: OpPop}}))
	err := machine.Run()
	if err == nil || !strings.Contains(err.Error(), "line 2: vm: stack underflow") {
		t.Errorf("got %v, want a stack underflow at line 2", err)
	}
}
