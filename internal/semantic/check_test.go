package semantic

import (
	"slices"
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
)

// checkSource returns the errors of the parser and the semantic analysis.
func checkSource(src string) []string {
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return errs
	}
	_, errs := NewResolver(prog).Resolve()
	return errs
}

const typeT = "TYPE T\nN AS INTEGER\nEND TYPE\n"

func TestCheckErrors(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		// Types.
		{"compare", `IF "a" = 1 THEN PRINT 1`, "1:8: type mismatch"},
		{"compare_unequal", "X = A$ <> B", "1:8: type mismatch"},
		{"if_string", `IF "a" THEN PRINT 1`, "1:4: type mismatch"},
		{"elseif_string", "IF A THEN\nPRINT 1\nELSEIF A$ THEN\nPRINT 2\nEND IF", "3:8: type mismatch"},
		{"while_string", "WHILE A$\nWEND", "1:7: type mismatch"},
		{"loop_string", "DO\nLOOP UNTIL A$", "2:12: type mismatch"},
		{"minus_string", `PRINT -"a"`, "1:8: type mismatch"},
		{"not_string", `PRINT NOT "a"`, "1:11: type mismatch"},
		{"sin", `PRINT SIN("a")`, "1:11: type mismatch"},
		{"len", "PRINT LEN(5)", "1:11: type mismatch"},
		{"environ_number", "PRINT ENVIRON$(1)", "1:16: ENVIRON$ with a number is not supported"},
		{"paint_pattern", "PAINT (1, 1), CHR$(85)", "1:15: PAINT with a pattern is not supported"},
		{"val", "PRINT VAL(5)", "1:11: type mismatch"},
		{"instr_start", `PRINT INSTR("a", "b", "c")`, "1:13: type mismatch"},
		{"and_string", `PRINT "a" AND 1`, "1:11: type mismatch"},
		{"subtract_strings", `PRINT "a" - "b"`, "1:11: type mismatch"},
		{"add_number", `PRINT "a" + 1`, "1:11: type mismatch"},
		{"add_deep", `PRINT (A$ + "b") + LEN(A$)`, "1:18: type mismatch"},
		{"string_index", `DIM A(3)` + "\n" + `PRINT A("x")`, "2:9: type mismatch"},
		{"case", "SELECT CASE N\nCASE \"a\"\nEND SELECT", "2:6: type mismatch"},
		{"case_range", "SELECT CASE N$\nCASE \"a\" TO 5\nEND SELECT", "2:13: type mismatch"},
		{"mid_statement", "MID$(A$, 1) = 5", "1:15: type mismatch"},
		{"let_string", `A = "x"`, "1:1: type mismatch"},
		{"let_number", "A$ = 5", "1:1: type mismatch"},
		{"let_array", "DIM A(3) AS STRING\nA(1) = 5", "2:1: type mismatch"},
		{"let_dim_as", "DIM A AS STRING\nA = 5", "2:1: type mismatch"},
		{"let_defstr", "DEFSTR A\nA = 5", "2:1: type mismatch"},
		{"const_type", "CONST C = \"a\"\nPRINT C * 2", "2:9: type mismatch"},
		{"call_string", "CALL S(\"a\")\nSUB S(X)\nEND SUB", "1:8: type mismatch"},
		{"call_number", "S 5\nSUB S(X$)\nEND SUB", "1:3: type mismatch"},
		{"function_argument", "PRINT F(\"a\")\nFUNCTION F(X)\nF = X\nEND FUNCTION", "1:9: type mismatch"},
		{"function_result", "A$ = F(1)\nFUNCTION F(X)\nF = X\nEND FUNCTION", "1:1: type mismatch"},
		{"result_variable", "FUNCTION F\nF = \"a\"\nEND FUNCTION", "2:1: type mismatch"},
		{"def_fn", "DEF FNA(X) = \"a\"", "1:14: type mismatch"},
		{"incr", "INCR A$", "1:6: type mismatch"},
		{"for_string", "FOR A$ = 1 TO 3\nNEXT", "1:5: type mismatch"},
		{"swap", "SWAP A, A$", "1:1: type mismatch"},
		{"line_input", "LINE INPUT A", "1:12: type mismatch"},
		{"open_number", "OPEN 5 FOR INPUT AS #1", "1:6: type mismatch"},
		{"scalar_for_array", "A = 1\nCALL S(A)\nSUB S(X())\nPRINT X(1)\nEND SUB", "2:8: type mismatch"},
		{"number_for_array", "CALL S(5)\nSUB S(X())\nPRINT X(1)\nEND SUB", "1:8: type mismatch"},
		{"array_for_scalar", "DIM A(3)\nCALL S(A())\nSUB S(X)\nEND SUB", "2:8: type mismatch"},
		{"string_array_for_number_array", "DIM A$(3)\nCALL S(A$())\nSUB S(X())\nEND SUB", "2:8: type mismatch"},
		{"field_type", typeT + "DIM P AS T\nP.N = \"a\"", "5:1: type mismatch"},
		{"record_as_value", typeT + "DIM P AS T\nPRINT P + 1", "5:9: type mismatch"},
		{"record_for_number", typeT + "DIM P AS T\nCALL S(P)\nSUB S(X)\nEND SUB", "5:8: type mismatch"},
		{"unknown_field", typeT + "DIM P AS T\nPRINT P.X", "5:7: TYPE T has no field X"},
		{"read_literal", "READ 5\nDATA 1", "1:6: a variable is expected"},

		// Number of subscripts.
		{"too_many", "DIM A(3): PRINT A(1, 2)", "1:17: wrong number of subscripts"},
		{"too_few", "DIM A(3,3): PRINT A(1)", "1:19: wrong number of subscripts"},
		{"assign_too_few", "DIM A(3,3)\nA(1) = 2", "2:1: wrong number of subscripts"},
		{"implicit", "A(1) = 2\nPRINT A(1, 2)", "2:7: wrong number of subscripts"},
		{"redim", "REDIM A(3)\nREDIM A(3,3)", "2:7: wrong number of subscripts"},
		{"shared", "DIM SHARED A(3)\nSUB S\nPRINT A(1,1)\nEND SUB", "3:7: wrong number of subscripts"},
		{"shared_statement", "DIM A(3)\nSUB S\nSHARED A()\nPRINT A(1,1)\nEND SUB", "4:7: wrong number of subscripts"},
		{"def_fn_array", "DIM A(3)\nDEF FNA(X) = A(X, 1)", "2:14: wrong number of subscripts"},
		{"param", "DIM A(3)\nCALL S(A())\nSUB S(X())\nPRINT X(1,1)\nEND SUB", "4:7: wrong number of subscripts"},
		{"param_passed_on", "DIM A(3)\nCALL S(A())\nSUB S(X())\nCALL T(X())\nEND SUB\nSUB T(Y())\nPRINT Y(1,1)\nEND SUB", "7:7: wrong number of subscripts"},
		{"two_calls", "DIM A(3), B(3,3)\nCALL S(A())\nCALL S(B())\nSUB S(X())\nPRINT UBOUND(X)\nEND SUB", "3:8: wrong number of subscripts"},
		{"function_arguments", "PRINT F(1, 2)\nFUNCTION F(X)\nF = X\nEND FUNCTION", "1:7: wrong number of arguments"},

		// Constants.
		{"const_let", "CONST N = 10: N = 3", "1:15: duplicate definition"},
		{"const_let_suffix", "CONST N = 10\nN% = 3", "2:1: duplicate definition"},
		{"const_let_string", "CONST A = 5\nA$ = \"x\"", "2:1: duplicate definition"},
		{"const_read", "CONST N = 10\nREAD N\nDATA 1", "2:6: duplicate definition"},
		{"const_input", "CONST N = 10\nINPUT N", "2:7: duplicate definition"},
		{"const_input_file", "CONST N = 10\nINPUT #1, N", "2:11: duplicate definition"},
		{"const_line_input", "CONST N = \"a\"\nLINE INPUT N", "2:12: duplicate definition"},
		{"const_for", "CONST N = 10\nFOR N = 1 TO 2\nNEXT", "2:5: duplicate definition"},
		{"const_incr", "CONST N = 10\nINCR N", "2:6: duplicate definition"},
		{"const_swap", "CONST N = 10\nSWAP A, N", "2:9: duplicate definition"},
		{"const_dim", "CONST N = 10\nDIM N", "2:5: duplicate definition"},
		{"const_dim_as", "CONST N = 10\nDIM N AS STRING", "2:5: duplicate definition"},
		{"const_twice", "CONST N = 10\nCONST N = 11", "2:1: duplicate definition"},
		{"const_in_sub", "CONST N = 10\nSUB S\nN = 3\nEND SUB", "3:1: duplicate definition"},
		{"const_shared", "CONST N = 10\nSUB S\nSHARED N\nEND SUB", "3:8: duplicate definition"},
		{"const_param", "SUB S(N)\nCONST N = 1\nEND SUB", "2:1: duplicate definition"},
		{"const_function", "CONST F = 5\nPRINT F\nFUNCTION F\nF = 1\nEND FUNCTION", "1:1: duplicate definition"},
		{"variable_sub", "S = 5\nSUB S\nEND SUB", "1:1: duplicate definition"},
		{"param_function", "SUB S(F)\nEND SUB\nFUNCTION F(X)\nF = X\nEND FUNCTION", "1:7: duplicate definition"},

		// Declarations.
		{"for_field", typeT + "DIM P AS T\nFOR P.N = 1 TO 3\nPRINT P.N\nNEXT", "5:5: the variable of FOR cannot be a field"},
		{"deftype_quote", "DEFINT \"", "1:8: expected a letter in DEFINT"},
		{"deftype_string", "DEFINT \"A", "1:8: expected a letter in DEFINT"},
		{"deftype_empty", "DEFINT", "1:7: expected a letter in DEFINT"},
		{"deftype_range", "DEFSTR A-", "1:10: expected a letter in DEFSTR"},
		{"type_itself", "PRINT 1\nTYPE T\nX AS T\nEND TYPE", "2:1: TYPE T contains itself"},
		{"type_itself_indirect", "TYPE T\nN AS INTEGER\nX AS U\nEND TYPE\nTYPE U\nY AS T\nEND TYPE", "1:1: TYPE T contains itself"},
		{"type_empty", "PRINT 1\nTYPE T\nEND TYPE", "2:1: TYPE T has no fields"},
		{"type_undefined", "DIM A AS FOO", "1:5: undefined TYPE FOO"},
		{"option_base", "OPTION BASE 13", "1:13: OPTION BASE must be 0 or 1"},
		{"option_base_name", "OPTION BASE N", "1:13: OPTION BASE must be 0 or 1"},
		{"string_length_variable", "N = 3\nDIM A AS STRING * N", "2:19: the length of a string must be a constant"},
		{"string_length_0", "DIM A AS STRING * 0", "1:19: the length of a string must be 1 or more"},
		{"field_length_0", "CONST Z = 0\nTYPE T\nN AS STRING * Z\nEND TYPE", "3:15: the length of a string must be 1 or more"},
		{"overflow", "A! = 1E39", "1:6: overflow"},
		{"overflow_negative", "A = -1D39", "1:5: overflow"},
		{"overflow_argument", "CALL S(1E39)\nSUB S(X)\nEND SUB", "1:8: overflow"},
		{"def_fn_in_sub", "SUB S\nDEF FNA(X) = X\nEND SUB", "2:1: DEF FN must be in the main program"},
		{"fn_value_in_main", "DEF FN A (X) = X\nFN A = 5", "2:1: FN A gets a value outside of its DEF FN"},
		{"fn_value_of_other", "DEF FN A (X) = X\nDEF FN B (X)\nFN A = 5\nFN B = 1\nEND DEF", "3:1: FN A gets a value outside of its DEF FN"},
		{"def_fn_in_block", "IF A THEN\nDEF FNA(X) = X\nEND IF", "2:1: DEF FN inside of a block"},

		// Number of arguments, in each place where an expression can stand.
		{"args_print", "DEF FNA(X, Y) = X + Y\nPRINT FNA(1)", "2:7: wrong number of arguments"},
		{"args_too_many", "DEF FNA(X, Y) = X + Y\nX = FNA(1, 2, 3)", "2:5: wrong number of arguments"},
		{"args_field_assign", "DEF FNA(X, Y) = X + Y\nTYPE T\nF AS INTEGER\nEND TYPE\nDIM P AS T\nP.F = FNA(1)", "6:7: wrong number of arguments"},
		{"args_const", "DEF FNA(X, Y) = X + Y\nCONST C = FNA(1)", "2:11: wrong number of arguments"},
		{"args_randomize", "DEF FNA(X, Y) = X + Y\nRANDOMIZE FNA(1)", "2:11: wrong number of arguments"},
		{"args_field_index", "DEF FNA(X, Y) = X + Y\nTYPE T\nF AS INTEGER\nEND TYPE\nDIM P(3) AS T\nP(FNA(1)).F = 2", "6:3: wrong number of arguments"},
		{"args_field_index_read", "DEF FNA(X, Y) = X + Y\nTYPE T\nF AS INTEGER\nEND TYPE\nDIM P(3) AS T\nPRINT P(FNA(1)).F", "6:9: wrong number of arguments"},
		{"args_poke", "DEF FNA(X, Y) = X + Y\nPOKE FNA(1), 2", "2:6: wrong number of arguments"},
		{"args_poke_value", "DEF FNA(X, Y) = X + Y\nPOKE 1, FNA(1)", "2:9: wrong number of arguments"},
		{"args_palette", "DEF FNA(X, Y) = X + Y\nPALETTE FNA(1), 2", "2:9: wrong number of arguments"},
		{"args_palette_color", "DEF FNA(X, Y) = X + Y\nPALETTE 1, FNA(1)", "2:12: wrong number of arguments"},
		{"args_get", "DEF FNA(X, Y) = X + Y\nDIM A%(100)\nGET (FNA(1), 0)-(3, 3), A%", "3:6: wrong number of arguments"},
		{"args_get_element", "DEF FNA(X, Y) = X + Y\nDIM A%(100)\nGET (0, 0)-(3, 3), A%(FNA(1))", "3:23: wrong number of arguments"},
		{"args_put", "DEF FNA(X, Y) = X + Y\nDIM A%(100)\nPUT (0, FNA(1)), A%", "3:9: wrong number of arguments"},
		{"args_nested", "DEF FNA(X, Y) = X + Y\nPRINT FNA(1, FNA(1))", "2:14: wrong number of arguments"},
		{"args_function_poke", "POKE 1, F(1)\nFUNCTION F(X, Y)\nF = X\nEND FUNCTION", "1:9: wrong number of arguments"},
		{"args_function_const", "CONST C = F(1, 2)\nFUNCTION F(X)\nF = X\nEND FUNCTION", "1:11: wrong number of arguments"},
		{"args_sub", "S 1, 2\nSUB S(X)\nEND SUB", "1:1: wrong number of arguments"},
		{"args_call", "CALL S(1)\nSUB S\nEND SUB", "1:1: wrong number of arguments"},
		{"args_only_declared", "DECLARE SUB S(X)\nS 1, 2", "2:1: wrong number of arguments"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			errs := checkSource(tc.src + "\n")
			if !slices.ContainsFunc(errs, func(e string) bool { return strings.HasPrefix(e, tc.want) }) {
				t.Errorf("errors %q, want %q", errs, tc.want)
			}
			for i, e := range errs {
				if slices.Contains(errs[:i], e) {
					t.Errorf("reported twice: %q", e)
				}
			}
		})
	}
}

// Valid programs that are near the errors above.
func TestCheckValid(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"const_hidden_by_param", "CONST N = 10\nCALL S(1)\nSUB S(N)\nN = 3\nEND SUB"},
		{"const_hidden_by_dim", "CONST N = 10\nSUB S\nDIM N AS STRING\nN = \"a\"\nEND SUB"},
		{"const_hidden_by_local", "CONST N = 10\nSUB S\nLOCAL N\nN = 3\nEND SUB"},
		{"const_hidden_by_static", "CONST N = 10\nSUB S\nSTATIC N\nN = N + 1\nEND SUB"},
		{"const_of_other_sub", "SUB S\nCONST N = 10\nEND SUB\nSUB T\nN = 3\nEND SUB\nN = 4"},
		{"const_and_array", "CONST N = 3\nDIM N(5)\nN(N) = 2"},
		{"const_in_branches", "IF A THEN\nCONST C = 1\nELSE\nCONST C = 2\nEND IF"},
		{"const_length", "CONST N = 4, M% = 2\nDIM A AS STRING * N, B(3) AS STRING * (N + M%)"},
		{"three_names", "A = 1\nA$ = \"x\"\nDIM A(2), A$(2,2)\nA(1) = A\nA$(1,1) = A$"},
		{"str_plus_string", "PRINT STR$(5) + \"a\""},
		{"function_suffix", "A$ = F$(1) + \"b\"\nN = G(1) + G%(2)\nFUNCTION F$(X)\nF$ = \"a\"\nEND FUNCTION\nFUNCTION G%(X)\nG = X\nEND FUNCTION"},
		{"function_as_string", "A$ = F(1) + F$(2)\nFUNCTION F(X) AS STRING\nF = \"a\"\nF$ = \"b\"\nEND FUNCTION"},
		{"function_other_variable", "FUNCTION F(X)\nF$ = \"a\"\nF = LEN(F$)\nEND FUNCTION"},
		{"recursion", "FUNCTION F(N)\nIF N < 2 THEN F = 1 ELSE F = N * F(N - 1)\nEND FUNCTION"},
		{"field_argument", "TYPE T\nN AS INTEGER\nS AS STRING * 5\nEND TYPE\nDIM P AS T, R(2) AS T\nCALL S(P.N, R(1).S, P)\nSUB S(A%, B$, C AS T)\nEND SUB"},
		{"array_passed_on", "DIM A(3,3)\nCALL S(A())\nSUB S(X())\nCALL T(X())\nEND SUB\nSUB T(Y())\nPRINT Y(1,2)\nEND SUB"},
		{"array_without_parentheses", "DIM A(3)\nCALL S(A)\nSUB S(X())\nPRINT X(1)\nEND SUB"},
		{"array_dim_after_call", "GOTO L\nM:\nCALL S(A)\nEND\nL:\nDIM A(3)\nGOTO M\nSUB S(X())\nPRINT X(1)\nEND SUB"},
		{"array_of_sub", "DIM A(3)\nSUB S\nA(1,2) = 5\nEND SUB\nSUB T\nDIM A(2,2) AS STRING\nA(1,1) = \"x\"\nEND SUB"},
		{"array_bare_shared", "A = 1\nDIM A(3)\nSUB S\nSHARED A\nPRINT A; A(1,2)\nEND SUB"},
		{"array_bare_shared_argument", "A(1) = 1\nSUB S\nSHARED A\nCALL T(A)\nEND SUB\nSUB T(X())\nPRINT X(1)\nEND SUB"},
		{"array_common", "COMMON SHARED A()\nDIM A(3,3)\nSUB S\nPRINT A(1,2)\nEND SUB"},
		{"array_like_sub", "DIM S$(3)\nS$(1) = \"a\"\nS$ = \"b\"\nCALL S\nSUB S\nEND SUB"},
		{"array_like_builtin", "DIM POS(3,3)\nPRINT POS(1,2)"},
		{"dim_in_branches", "IF A THEN\nDIM B AS STRING\nELSE\nDIM B AS INTEGER\nEND IF\nB = 1"},
		{"string_compare", "IF A$ < \"b\" AND C$ >= D$ THEN PRINT -(A$ = B$)"},
		{"string_case", "SELECT CASE A$\nCASE \"a\" TO \"c\", IS > \"x\"\nEND SELECT"},
		{"instr", "PRINT INSTR(\"abc\", \"b\"); INSTR(2, \"abc\", \"b\")"},
		{"string_dollar", "PRINT STRING$(3, 65); STRING$(3, \"a\"); FRE(\"\"); FRE(0)"},
		{"def_fn_main_variable", "DIM K AS STRING\nK = \"a\"\nDEF FNA$(X$) = X$ + K\nPRINT FNA$(\"b\")"},
		{"def_fn_block", "DEF FNA$(N)\nFNA$ = \"a\"\nFN A$ = \"b\"\nEND DEF"},
		{"shared_as_string", "SUB S\nSHARED A AS STRING\nA = \"x\"\nEND SUB\nA = \"y\""},
		{"system_variables", "DATE$ = \"01-01-2000\"\nIF INKEY$ = \"\" THEN PRINT TIMER + ERR"},
		{"lset_records", typeT + "TYPE U\nN AS INTEGER\nEND TYPE\nDIM P AS T, Q AS U\nLSET P = Q"},
		{"nested_type", typeT + "TYPE U\nA AS T\nB AS T\nEND TYPE\nDIM Q AS U\nQ.A.N = 5\nQ.A = Q.B"},
		{"get_put_records", typeT + "DIM P AS T\nOPEN \"f\" FOR RANDOM AS #1 LEN = LEN(P)\nPUT #1, 1, P\nGET #1, 1, P"},
		{"line_input_file_number", "LINE INPUT #1, A%"},
		{"sprite", "DIM A%(100)\nGET (0,0)-(3,3), A%\nPUT (9,9), A%(50), PSET"},
		{"overflow_double", "A# = 1E39\nB! = 3E38\nPRINT 1E39"},
		{"deftype", "DEFINT A-C, X\nDEFSTR S: S = \"a\"\nOPTION BASE 1"},
		{"for_dotted_name", "FOR P.N = 1 TO 3\nPRINT P.N\nNEXT P.N"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if errs := checkSource(tc.src + "\n"); len(errs) > 0 {
				t.Errorf("false errors: %q", errs)
			}
		})
	}
}
