package vm

import (
	"strings"
	"testing"
)

func TestSemantics(t *testing.T) {
	runCases(t, []vmCase{
		{"vm_semantics", `READ A
RESTORE L2
READ B
PRINT B
Q$ = Q$ + "x"
PRINT Q$
N = 3
FOR I = 1 TO N
N = 5
NEXT
PRINT I
END
L1:
DATA 1
L2:
DATA 2
`, "", "2 x 4"},
		{"vm_for_nested_same_var", "FOR I = 1 TO 2\nFOR J = 1 TO I\nPRINT I * 10 + J\nNEXT J\nNEXT I\n", "", "11 21 22"},
		{"vm_for_step_once", "S = 1\nFOR I = 1 TO 3 STEP S\nS = 9\nNEXT I\nPRINT I\n", "", "4"},

		{"vm_data_in_block", "READ A\nPRINT A\nFOR I = 1 TO 1\nDATA 7\nNEXT I\n", "", "7"},
		{"vm_data_order", `FOR I = 1 TO 5
READ A
PRINT A
NEXT I
DATA 1
IF 0 THEN
DATA 2
ELSE
DATA 3
END IF
SUB S
DATA 4
END SUB
DATA 5
`, "", "1 2 3 4 5"},
		{"vm_restore_line_number", "10 DATA 1\n20 DATA 2\n30 RESTORE 20\n40 READ A\n50 PRINT A\n", "", "2"},
		{"vm_restore_in_sub", `CALL S
SUB S
RESTORE L
READ A
RESTORE M
READ B
PRINT A; B
L:
DATA 8
END SUB
DATA 5
M:
DATA 6
`, "", "8 6"},

		{"vm_nested_select", `SELECT CASE 1
CASE 1
SELECT CASE 5
CASE 5
PRINT "in"
END SELECT
PRINT "out"
CASE 2
PRINT "wrong"
END SELECT
`, "", "in out"},
		{"vm_select_in_case_expression", `SELECT CASE 1
CASE F(9)
PRINT "wrong"
CASE 1
PRINT "right"
END SELECT
FUNCTION F (N)
SELECT CASE N
CASE 9
F = 2
END SELECT
END FUNCTION
`, "", "right"},
		{"vm_on_gosub_once", `X = 1
ON X GOSUB a, b
PRINT "end"; X
END
a:
PRINT "a"
X = 2
RETURN
b:
PRINT "b"
RETURN
`, "", "a end 2"},
		{"vm_on_goto_out_of_range", "ON 3 GOTO a\nPRINT \"next\"\nEND\na:\nPRINT \"a\"\n", "", "next"},

		{"vm_string_array", "DIM S$(2)\nPRINT \"[\"; S$(1); \"]\"\n", "", "[]"},
		{"vm_string_array_as", "DIM S(2) AS STRING\nPRINT \"[\"; S(1); \"]\"\n", "", "[]"},
		{"vm_unset_string", "PRINT \"[\"; A$; \"]\"; A\n", "", "[] 0"},
		{"vm_defstr", "DEFSTR S\nPRINT \"[\"; S1; \"]\"; X\nS1 = S1 + \"a\"\nPRINT S1\n", "", "[] 0 a"},
		{"vm_defstr_local", "DEFSTR S\nCALL P\nSUB P\nPRINT \"[\"; S1; \"]\"\nEND SUB\n", "", "[]"},
		{"vm_unset_string_function", "PRINT \"[\"; F$(1); \"]\"\nFUNCTION F$ (N)\nEND FUNCTION\n", "", "[]"},

		{"vm_convert_as", `DIM N AS INTEGER, L AS LONG, A(2) AS INTEGER
N = 2.5
L = 70000.6
A(1) = 3.5
PRINT N; L; A(1)
`, "", "2 70001 4"},
		{"vm_convert_suffix", "N% = 10 / 4\nPRINT N%\n", "", "2"},
		{"vm_convert_defint", "DEFINT A-Z\nN = 7 / 2\nPRINT N\n", "", "4"},
		{"vm_convert_param", `CALL S(2.6, 1.5)
SUB S (N AS INTEGER, M)
PRINT N; M
END SUB
SUB T (N)
END SUB
`, "", "3 1.5"},
		{"vm_convert_result", "PRINT F%(5); G(5)\nFUNCTION F% (N)\nF% = N / 3\nEND FUNCTION\nFUNCTION G (N) AS INTEGER\nG = N / 3\nEND FUNCTION\n", "", "2 2"},
		{"vm_type_per_procedure", `CALL S
CALL T
SUB S
DIM N AS INTEGER
N = 1.6
PRINT N
END SUB
SUB T
N = 1.6
PRINT N
END SUB
`, "", "2 1.6"},

		{"vm_record_param", `TYPE PT
X AS INTEGER
N AS STRING
END TYPE
DIM P AS PT
P.X = 3.6
P.N = "a"
CALL S(P, 1)
PRINT P.X; P.N
CALL S((P), 1)
PRINT P.X
SUB S (Q AS PT, K)
PRINT Q.X; Q.N
CALL U(Q)
Q.N = Q.N + "b"
END SUB
SUB U (R AS PT)
R.X = R.X + K + 1
END SUB
`, "", "4 a 5 ab 5 ab 5"},

		{"vm_record_shared", `TYPE PT
X AS INTEGER
END TYPE
CALL S
PRINT P.X
SUB S
P.X = P . X + 1.6
END SUB
DIM SHARED P AS PT
`, "", "2"},

		{"vm_labels_per_procedure", `CALL S
CALL T
GOTO L
PRINT "wrong"
L:
PRINT "main"
END
SUB S
GOTO L
PRINT "wrong"
L:
PRINT "S"
END SUB
SUB T
GOSUB L
EXIT SUB
L:
PRINT "T"
RETURN
END SUB
`, "", "S T main"},
	})
}

func TestSemanticErrors(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"vm_restore_unknown", "RESTORE nope\n", `undefined label "nope" in RESTORE`},
		{"vm_restore_at_end", "DATA 1\nRESTORE L\nREAD A\nL:\n", "Error 4: Out of DATA in line 3"},
		{"vm_goto_other_procedure", "GOTO L\nSUB S\nL:\nEND SUB\n", `undefined label "L"`},
		{"vm_type_mismatch", "A$ = 5\n", "Error 13: Type mismatch in line 1"},
		{"vm_overflow", "A% = 40000\n", "Error 6: Overflow in line 1"},
		{"vm_record_expected", "TYPE PT\nX AS INTEGER\nEND TYPE\nCALL S(5)\nSUB S (Q AS PT)\nEND SUB\n", "expects a PT record"},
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

// ON x GOTO must not leave its value on the operand stack.
func TestOnGotoStack(t *testing.T) {
	out, machine, err := runInput(t, "again:\nN = N + 1\nIF N <= 1000 THEN\nON 1 GOTO again\nEND IF\nPRINT N\n", "")
	if err != nil || strings.TrimSpace(out) != "1001" {
		t.Fatalf("got %q, error %v", out, err)
	}
	if machine.sp != 0 {
		t.Errorf("stack pointer is %d at the end, want 0", machine.sp)
	}
	if len(machine.stack) > 8 {
		t.Errorf("the stack grew to %d values", len(machine.stack))
	}
}
