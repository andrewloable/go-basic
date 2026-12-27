package integration

import (
	"fmt"
	"strings"
	"testing"
)

// Programs that gave another result on the VM than as a compiled program.
func TestBehaviourVMFix(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "const_expressions", want: "10 -1 20 ab 8", src: "CONST N = 10\nCONST T = 3 > 2\nCONST M = N * 2\nCONST A$ = \"a\"\nCONST B$ = A$ + \"b\"\nCONST L = LEN(\"abc\") + 5\nPRINT N; T; M; B$; L\n"},
		{name: "const_suffix", want: "3 4 2.5", src: "CONST A% = 2.7\nCONST B& = A% + .6\nCONST C# = 2.5\nPRINT A%; B&; C#\n"},
		{name: "array_without_dim", want: "5 0 7 [] x", src: "B(3) = 5\nPRINT B(3); B(10)\nG(2, 10) = 7\nPRINT G(2, 10); \"[\"; S$(1); \"]\"\nS$(1) = \"x\"\nPRINT S$(1)\n"},
		{name: "ubound_only_use", want: "10 0", src: "PRINT UBOUND(A); LBOUND(A)\n"},
		{name: "erase_before_use", want: "0 5", src: "ERASE A\nPRINT A(3)\nA(3) = 5\nPRINT A(3)\n"},
		{name: "erase_static_keeps_bounds", want: "2 4 0 []", src: "CONST N = 2\nDIM A(N TO N * 2), S$(3)\nA(3) = 5\nS$(1) = \"x\"\nERASE A, S$\nPRINT LBOUND(A); UBOUND(A); A(3); \"[\"; S$(1); \"]\"\n"},
		{name: "erase_records", exact: true, want: " 0 [   ] 7 \n", src: "TYPE T\nX AS INTEGER\nS AS STRING * 3\nEND TYPE\nDIM P(3) AS T\nP(1).X = 4\nP(1).S = \"abc\"\nERASE P\nPRINT P(1).X; \"[\"; P(1).S; \"]\";\nP(1).X = 7\nPRINT P(1).X\n"},
		{name: "clear_arrays", want: "0 [] 0 6", src: "DIM A(3), S$(2)\nREDIM D(4)\nA(1) = 5\nS$(1) = \"x\"\nD(1) = 4\nCLEAR\nPRINT A(1); \"[\"; S$(1); \"]\"\nREDIM D(6)\nPRINT D(1); UBOUND(D)\n"},
		{name: "round_operands", want: "2 4 1 3", src: "X = 2.6\nY = 3.7\nPRINT 7 \\ X; Y AND 7; 7 MOD X; NOT -Y\n"},
		{name: "large_integers", want: "-1 -1 -1 -1", src: "A& = 2000000000\nB& = -2000000000\nPRINT A& * A& * A& > 7D+27; A& * A& * B& < -7D+27; A& * A& * 2 + A& * A& * 2 > 1D+19; B& * A& * 2 - A& * A& * 2 < -1D+19\n"},
		// Any numeric suffix names the result of a FUNCTION without suffix; the
		// name with another suffix is a variable if the FUNCTION has one.
		{name: "result_other_suffix", want: "3 8 0", src: "PRINT F(2); G(7); H%(1)\nFUNCTION F (N)\nF% = N + 1\nEND FUNCTION\nFUNCTION G (N)\nG# = N\nG& = G + 1\nEND FUNCTION\nFUNCTION H% (N)\nH! = N\nEND FUNCTION\n"},

		// The parts without ON ERROR and CLS of rows that the VM skips.
		{name: "column_after_input_and_using", exact: true, stdin: "x\n", src: "PRINT 1, 2;\nINPUT A$\nPRINT 3, A$\nPRINT USING \"###\"; 5;\nPRINT TAB(10); \"z\"\n",
			want: " 1             2 ?  3            x\n  5      z\n"},
		{name: "mid_statement_lengths", want: "abx", src: "A$ = \"abc\"\nMID$(A$, 2, 0) = \"x\"\nMID$(A$, 3, 5) = \"xyz\"\nPRINT A$\n"},
		{name: "exit_sub_in_gosub_of_sub", want: "g back", src: "CALL S\nPRINT \"back\"\nSUB S\nGOSUB G\nPRINT \"wrong\"\nEXIT SUB\nG:\nPRINT \"g\"\nIF ABS(1) = 1 THEN EXIT SUB\nRETURN\nEND SUB\n"},
		{name: "goto_out_of_blocks", want: "1 out", src: "FOR I = 1 TO 3\nWHILE ABS(1) = 1\nSELECT CASE I\nCASE 1\nPRINT I\nEXIT WHILE\nCASE 2\nGOTO OUT1\nEND SELECT\nWEND\nNEXT\nOUT1:\nPRINT \"out\"\n"},
	})
}

// A fatal error has the same text in both backends. The VM adds the line.
func TestVMErrorText(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
		line            int
	}{
		{"division", "A = 0\nPRINT 5 / A\n", "Error 11: Division by zero", 2},
		{"int_division", "A = 0\nPRINT 5 \\ A\n", "Error 11: Division by zero", 2},
		{"mod", "A = 0\nPRINT 5 MOD A\n", "Error 11: Division by zero", 2},
		{"overflow", "X = 40000\nA% = X\n", "Error 6: Overflow", 2},
		{"overflow_mki", "X = 40000\nPRINT LEN(MKI$(X))\n", "Error 6: Overflow", 2},
		{"overflow_and", "X = 1E10\nPRINT X AND 1\n", "Error 6: Overflow", 2},
		{"subscript", "DIM A(3)\nI = 10\nA(I) = 5\n", "Error 9: Subscript out of range", 3},
		{"erased", "REDIM A(3)\nERASE A\nA(1) = 1\n", "Error 9: Subscript out of range", 3},
		{"erased_variable_bound", "N = 3\nDIM A(N)\nERASE A\nPRINT A(1)\n", "Error 9: Subscript out of range", 4},
		{"cleared_dynamic", "REDIM A(3)\nCLEAR\nPRINT A(1)\n", "Error 9: Subscript out of range", 3},
		{"data", "READ A$\n", "Error 4: Out of DATA", 1},
		{"function_call", "X = -1\nPRINT SQR(X)\n", "Error 5: Illegal function call", 2},
		{"mid_statement", "A$ = \"abc\"\nMID$(A$, 4) = \"x\"\n", "Error 5: Illegal function call", 2},
		{"file_missing", "OPEN \"no.txt\" FOR INPUT AS #1\n", "Error 53: File not found", 1},
		{"file_number", "PRINT EOF(1)\n", "Error 52: Bad file number", 1},
		{"input_end", "INPUT A\n", "Error 62: Input past end of file", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			src := tc.src + "PRINT \"finished\"\n"
			runFatal(t, src, tc.want, "finished")
			_, err := vmExec(t, src, "")
			want := fmt.Sprintf("vm runtime error: %s in line %d", tc.want, tc.line)
			if err == nil || !strings.HasSuffix(err.Error(), want) {
				t.Errorf("VM error %v, want %q", err, want)
			}
		})
	}
}

// A CONST with a variable is a compile error in the VM and not the value 0.
func TestVMConstErrors(t *testing.T) {
	for _, src := range []string{"X = 5\nCONST N = X + 1\n", "CONST N = LEN(X$)\n", "CONST N = A(1)\n"} {
		if _, err := vmRun(src, ""); err == nil || !strings.Contains(err.Error(), "not a constant expression") {
			t.Errorf("%q: error %v", src, err)
		}
	}
}
