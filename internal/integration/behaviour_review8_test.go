package integration

import (
	"strings"
	"testing"
)

// Combinations of the checks before code generation, the names of unsupported
// functions, SHELL, and the choice of the window and the sound.
func TestBehaviourReview8(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "own_dir_file_shell", vmSkip: vmShellOrder, want: "a.txt: 3 2 shell", src: `CONST NAMES = 2
DIM DIR$(NAMES)
DIR$(1) = "a.txt": DIR$(2) = "b.txt"
OPEN DIR$(1) FOR OUTPUT AS #1
FOR I = 1 TO 3
IF I = 2 THEN PRINT #1, "two" ELSE PRINT #1, "x"
NEXT
CLOSE #1
OPEN DIR$(1) FOR INPUT AS #1
DO UNTIL EOF(1)
LINE INPUT #1, L$
N = N + 1
IF L$ = "two" THEN AT = N
LOOP
CLOSE #1
KILL DIR$(1)
PRINT DIR$(1); ":"; N; AT
SHELL "echo shell"
`},
		{name: "const_record_array_exit", want: "2 bob 20 4", src: `DECLARE FUNCTION Find% (L() AS Item, Nm$)
CONST N = 4
TYPE Size
W AS INTEGER
END TYPE
TYPE Item
N AS STRING * 3
S AS Size
END TYPE
DIM SHARED L(1 TO N) AS Item
FOR I = 1 TO N
L(I).N = MID$("annbobcatdog", I * 3 - 2, 3)
L(I).S.W = I * 10
NEXT
K% = Find%(L(), "bob")
PRINT K%; L(K%).N; L(K%).S.W; N
FUNCTION Find% (L() AS Item, Nm$)
FOR I = 1 TO UBOUND(L)
IF L(I).N = Nm$ THEN
Find% = I
EXIT FUNCTION
END IF
NEXT
END FUNCTION
`},
		{name: "own_screen_window_sound", vmSkip: "the VM has no PSET", want: "7 3 done", src: `DIM SCREEN(3)
DEF FNP(X) = POINT(X, 1)
SCREEN(1) = 7
SCREEN 9
IF SCREEN(1) = 7 THEN PSET (5, 1), 3: BEEP
A = SCREEN(1): B = FNP(5)
SCREEN 0
PRINT A; B; "done"
`},
	})
}

// Valid programs near the border of the compile-time checks: none may get an
// error, and Go code must come out.
func TestReview8ValidPrograms(t *testing.T) {
	for _, text := range strings.Split(review8Valid, "=== ")[1:] {
		name, src, _ := strings.Cut(text, "\n")
		t.Run(name, func(t *testing.T) {
			_, parseErrs, semErrs, err := transpile(src)
			if len(parseErrs) != 0 || len(semErrs) != 0 || err != nil {
				t.Errorf("errors %v %v %v for\n%s", parseErrs, semErrs, err, src)
			}
		})
	}
}

const review8Valid = `
=== def_scoped_fn
DEFSNG A-Z
PRINT F("abcdefg")
DEFSTR A-E, G-Z
FUNCTION F (T)
F = LEN(T)
END FUNCTION
=== common_2d
COMMON SHARED G() AS SINGLE
REDIM G(2, 5) AS SINGLE
CALL I
SUB I
G(1, 1) = 5: PRINT G(1, 1)
END SUB
=== field_arrays
DIM F$(2)
OPEN "v.tmp" FOR RANDOM AS #1 LEN = 4
FIELD #1, 2 AS F$(1), 2 AS F$(2)
LSET F$(1) = "ab"
PRINT F$(1)
CLOSE #1: KILL "v.tmp"
=== close_multi
OPEN "a.tmp" FOR OUTPUT AS #1: OPEN "b.tmp" FOR APPEND AS #2
CLOSE #1, #2
NAME "a.tmp" AS "c.tmp"
KILL "c.tmp": KILL "b.tmp"
PRINT "ok"
=== data_keywords
READ A$, B$, C$
PRINT A$; " "; B$; " "; C$
DATA DIR$, SCREEN(1, EXIT
=== param_like_type
TYPE Obj
N AS INTEGER
END TYPE
DIM Obj AS Obj
Obj.N = 3
CALL S(Obj)
SUB S (Obj AS Obj)
PRINT Obj.N
END SUB
=== unused_sub_ubound2
PRINT "ok"
SUB S (X())
FOR I = LBOUND(X, 2) TO UBOUND(X, 2): NEXT
END SUB
=== unused_sub_ubound2_called
DIM A(3, 4)
CALL S(A())
SUB S (X())
PRINT UBOUND(X, 2)
END SUB
=== array_never_used
CALL S(A())
PRINT "ok"
SUB S (X())
END SUB
=== exit_mix
DO
WHILE 1
FOR I = 1 TO 2
IF I = 1 THEN PRINT I: EXIT DO
NEXT
WEND
LOOP
=== sub_name_vs_field
TYPE T
Show AS INTEGER
END TYPE
DIM R AS T
R.Show = 5
Show R.Show
SUB Show (N%)
PRINT N%
END SUB
=== function_name_vs_field
TYPE T
F AS INTEGER
END TYPE
DIM R AS T
R.F = F(5)
PRINT R.F
FUNCTION F (N)
F = N + 1
END FUNCTION
=== const_vs_field
CONST X = 5
TYPE T
X AS INTEGER
END TYPE
DIM R AS T
R.X = X + 1
PRINT R.X
=== const_vs_label
CONST Top = 5
Top2: PRINT Top
=== const_vs_array
CONST N = 5
DIM N$(3)
PRINT UBOUND(N$)
=== for_shared_counter
DIM SHARED I AS INTEGER
CALL S
PRINT I
SUB S
FOR I = 1 TO 2: NEXT
END SUB
=== local_dim_scalar_same_fn_param
PRINT F(1)
FUNCTION F (X AS INTEGER)
DIM Y AS INTEGER
Y = X + 1: F = Y
END FUNCTION
=== function_result_accum
PRINT F%(3)
FUNCTION F% (N AS INTEGER)
R = 0
FOR I = 1 TO N: R = R + I: NEXT
F% = R
END FUNCTION
=== function_read_result
PRINT F(3)
FUNCTION F (N)
FOR I = 1 TO N: F = F + I: NEXT
END FUNCTION
=== fn_def_after_use_in_print_using
PRINT USING "#.#"; F
FUNCTION F
F = 1.5
END FUNCTION
=== string_function_in_case
SELECT CASE UCASE$("y")
CASE "Y": PRINT "y"
CASE ELSE
END SELECT
=== empty_blocks
IF 1 THEN
END IF
FOR I = 1 TO 1: NEXT
SELECT CASE 1
END SELECT
PRINT "ok"
=== long_line_numbers
65000 GOTO 65529
65001 PRINT 1
65529 PRINT 2
=== lineno_sub_mix
10 CALL S
20 END
SUB S
PRINT 2
END SUB
=== next_without_var_nested
FOR I = 1 TO 3
FOR J = 1 TO 1
NEXT
NEXT
PRINT J + 1
=== nospace_if
A=1:IF A=1THEN PRINT"a"
=== tb_function_int
A = CEIL(2.1): PRINT A
=== tb_select_exit
SELECT CASE 1
CASE 1
PRINT 1
EXIT SELECT
END SELECT
=== tb_def_fn_local
DEF FNX(A)
LOCAL B
B = A + 1
FNX = B
END DEF
PRINT FNX(2)
=== tb_shared_multi
A = 1: B = 2
CALL S
SUB S
SHARED A, B
PRINT A + B
END SUB
=== name_statement_var
NAMES$ = "n": PRINT NAMES$
=== arr_neg
DIM A(-5 TO -1)
A(-3) = 1: PRINT A(-3)
=== arr_expr_idx
DIM A(3, 3)
I = 1: J = 1
A(I + 1, J * 2) = 1
PRINT A(2, 2)
=== arr_idx_arr
DIM A(3), B(3)
B(1) = 2: A(B(1)) = 9: PRINT A(B(1))
=== str_arr_2d
DIM S$(1 TO 2, 1 TO 2)
S$(2, 1) = "z": PRINT S$(2, 1)
=== mid_assign_arr
DIM S$(2)
S$(1) = "abc": MID$(S$(1), 2) = "X": PRINT S$(1)
=== rec_fixed_in_fn
TYPE T
N AS STRING * 3
END TYPE
DIM R AS T
R.N = "bob"
PRINT E$(R.N)
FUNCTION E$ (X$)
E$ = X$
END FUNCTION
=== rec_field_in_builtin
TYPE T
N AS STRING * 3
END TYPE
DIM R(2) AS T
R(1).N = "bob"
PRINT UCASE$(R(1).N)
=== rec_array_shared_const
CONST M = 4
TYPE T
N AS INTEGER
END TYPE
DIM SHARED R(1 TO M) AS T
CALL S
SUB S
FOR I = 1 TO M: R(I).N = I: NEXT
PRINT R(M).N
END SUB
=== const_list_sub_dim
CONST M = 4
CALL S
SUB S
DIM L(M) AS STRING * M
PRINT UBOUND(L)
END SUB
=== recursion_strings
PRINT R$("abc")
FUNCTION R$ (S$)
IF LEN(S$) = 0 THEN R$ = "" ELSE R$ = R$(MID$(S$, 2)) + LEFT$(S$, 1)
END FUNCTION
=== ucase_kw_mixed
DiM a As InTeGeR
a = 1: pRiNt A
=== spaces_paren
DIM A (5)
PRINT UBOUND (A)
=== print_array_paren_space
DIM A(2)
A (1) = 3
PRINT A (1)
=== shared_type_nested_sub
TYPE T
N AS INTEGER
END TYPE
DIM R AS T
R.N = 5
CALL S
SUB S
SHARED R AS T
PRINT R.N
END SUB
=== shared_record_no_as
TYPE T
N AS INTEGER
END TYPE
DIM R AS T
R.N = 5
CALL S
SUB S
SHARED R AS T
CALL U(R)
END SUB
SUB U (Q AS T)
PRINT Q.N
END SUB
=== implicit_string_array_param
W$(1) = "q"
CALL S(W$())
SUB S (A$())
PRINT A$(1)
END SUB
=== as_string_param_with_suffix_arg
DIM W(2) AS STRING
W(1) = "q"
CALL S(W())
SUB S (A() AS STRING)
PRINT A(1)
END SUB
=== suffix_array_as_type
DIM W(2) AS STRING
W(1) = "q"
CALL S(W())
SUB S (A$())
PRINT A$(1)
END SUB
=== suffix_access_dimmed_as
DIM W(2) AS STRING
W$(1) = "q"
PRINT W(1)
=== suffix_access_int
DIM W(2) AS INTEGER
W%(1) = 3
PRINT W(1)
=== defint_suffix_same
DEFINT A-Z
W = 3
PRINT W%
=== defint_array_suffix_same
DEFINT A-Z
DIM W(3)
W%(2) = 3
PRINT W(2)
=== str_eq_num_fn
PRINT LEN("a") = 1
=== chain_compare_types
IF (A$ = "") = -1 THEN PRINT "ok"
=== input_types
INPUT A, B$
PRINT 1; "s"
=== lineinput_prompt
LINE INPUT "p"; A$
PRINT " end"
=== beep_text
BEEP: PRINT "ok"
=== sound_only
PLAY "L64C"
PRINT "ok"
=== const_two_scopes
CALL A1: CALL A2
SUB A1
CONST Q = 1
PRINT Q;
END SUB
SUB A2
CONST Q = 2
PRINT Q
END SUB
=== const_local_and_main_var
Q = 5
PRINT Q;
CALL A1
SUB A1
CONST Q = 1
PRINT Q
END SUB
=== select_const_str
CONST YES$ = "y"
A$ = "y"
SELECT CASE A$
CASE YES$: PRINT "y"
END SELECT
=== select_const_str_nosuffix
CONST YES$ = "y"
SELECT CASE "y"
CASE YES: PRINT "y"
END SELECT
=== const_nosuffix_str_use_suffix
CONST YES = "y"
PRINT YES$
=== dim_shared_multi_suffix
DIM SHARED A%, B$
A% = 1: B$ = "b"
CALL S
SUB S
PRINT A%; B$
END SUB
=== select_exit_for_function
PRINT F(5)
FUNCTION F (N)
FOR I = 1 TO N
SELECT CASE I
CASE 2
F = I
EXIT FUNCTION
END SELECT
NEXT
END FUNCTION
=== type_with_comments
TYPE T ' a type
' comment
N AS INTEGER ' field

END TYPE
DIM R AS T: R.N = 5: PRINT R.N
=== type_recursive_name_field
TYPE NODE
NEXTN AS INTEGER
END TYPE
DIM L(5) AS NODE
L(1).NEXTN = 5
PRINT L(L(1).NEXTN - 4).NEXTN
`
