package integration

import "testing"

// BASIC names are case-insensitive; Go names are not.
func TestBehaviourCase(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "case_insensitive", src: "Total = 5\ntotal = total + 1\nPRINT TOTAL\n", want: "6"},
		{name: "case_label", src: "GOTO Done\nPRINT \"no\"\nDONE:\nPRINT \"yes\"\n", want: "yes"},
		{name: "case_sub", src: "CALL Show\nSUB SHOW\nPRINT \"s\"\nEND SUB\n", want: "s"},
		{name: "case_suffix_distinct", src: "A% = 1\na$ = \"x\"\nPRINT A%; A$\n", want: "1 x"},
		{name: "case_dotted", src: "P.X = 5\np.x = P.x + 1\nPRINT p.X\n", want: "6"},
		{name: "case_data_word", src: "Foo = 1\nREAD w$\nPRINT W$; FOO\nDATA foo\n", want: "foo 1"},
		{name: "case_function", src: "PRINT twice(4)\nFUNCTION Twice(N)\nTWICE = n * 2\nEND FUNCTION\n", want: "8"},
		{name: "case_type_field_suffix", vmSkip: vmNoRecordArrays, src: "xcoor = 1\nTYPE Pt\nXCoor AS INTEGER\nEND TYPE\nDIM A(3) AS PT\na(1).XCOOR% = 4\nPRINT A(1).XCoor%; XCOOR\n", want: "4 1"},
		{name: "case_def_fn", src: "DEF FNdbl(X) = x * 2\nPRINT fnDBL(4)\n", want: "8"},
		{name: "case_array", src: "DIM Arr(3)\narr(1) = 7\nPRINT ARR(1)\n", want: "7"},
	})
}
