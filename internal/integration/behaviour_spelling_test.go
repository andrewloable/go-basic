package integration

import (
	"strings"
	"testing"
)

func TestBehaviourSpelling(t *testing.T) {
	const vmFiles = "the VM has no random files"
	runBehaviour(t, []behaviourCase{
		{name: "print_file", src: "OPEN \"O\",#1,\"T\"\nPRINT#1,\"a\"\nWRITE#1,2,\"b\"\n?#1, \"c, d\"\nCLOSE#1\n" +
			"OPEN \"T\" FOR INPUT AS#1\nINPUT#1,A$\nINPUT#1,N,B$\nLINE INPUT#1,C$\nCLOSE#1\nPRINT A$; N; B$; C$\n", want: "a 2 bc, d"},
		{name: "random_file", vmSkip: vmFiles, src: "OPEN \"R\",#1,\"T\",4\nFIELD#1,4 AS A$\nLSET A$=\"one\"\nPUT#1,1\nLSET A$=\"two\"\nPUT#1,2\n" +
			"GET#1,1\nPRINT A$\nSEEK#1,2\nGET#1\nPRINT A$\nCLOSE#1\n", want: "one two"},
		{name: "question", src: "? \"A\"\n?\"B\";:?1;\nIF 1 THEN?\"C\"ELSE?\"D\"\n", want: "A B 1 C"},
		{name: "go_to", src: "GO TO 20\n10 PRINT \"no\"\n20 GO SUB 100\nIF 1 THEN GO TO 30\nPRINT \"no\"\n30 X = 2\nON X GO TO 10, 40\n40 ON X GO SUB 10, 100\nEND\n100 PRINT \"sub\"\nRETURN\n", want: "sub sub"},
		{name: "go_variable", src: "GO = 2\nFOR I = GO TO 3\nPRINT I\nNEXT\n", want: "2 3"},
		{name: "continuation", src: "A = 1 + _\n  2\nPRINT \"a\"; _\n  A\nIF A = 3 AND _\n  A > 1 THEN _\n  PRINT \"_\" ' x _\nPRINT \"end\"\n", want: "a 3 _ end"},
		{name: "bounds_colon", src: "N = 8\nDIM A(5:N), B%(1:2, -1:3): PRINT LBOUND(A); UBOUND(A); LBOUND(B%, 2)\nA(8) = 4\nB%(2, -1) = 7\nPRINT A(8); B%(2, -1)\n", want: "5 8 -1 4 7"},
		{name: "array_parameter_dimensions", src: "DECLARE SUB T(A(1), B%(2), C)\nDIM A(3), B%(2, 2)\nA(1) = 5\nB%(1, 2) = 6\nCALL T(A(), B%(), 7)\nPRINT A(2)\nSUB T(A(1), B%(2), C)\nA(2) = A(1) + B%(1, 2) + C\nEND SUB\n", want: "18"},
		{name: "key_off", src: "KEY OFF: PRINT \"a\"\nkey on\nIF 1 THEN KEY OFF: PRINT \"b\"\n", want: "a b"},
		{name: "numbers", src: "10 FOR I=1TO5STEP2:PRINT I;:NEXT\n20 IF I=7THEN40ELSE30\n30 PRINT \"no\"\n40 IF I THEN60ELSE30\n60 GOSUB100\n70 PRINT 7MOD4;&H1E;1E1;1D1\n80 GOTO110\n100 PRINT \"sub\":RETURN\n110 END\n", want: "1 3 5 sub 3 30 10 10"},
	})
}

// Both backends must report these errors at the right place.
func TestSpellingErrors(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"line_after_continuation", "A = 1 + _\n  2\nPRINT DIR$(\"x\")\n", "3:7: DIR$ is not supported"},
		{"in_continued_line", "A$ = \"x\" + _\n  DIR$(\"x\")\n", "2:3: DIR$ is not supported"},
		{"double_then_number", "X = B#1\n", "1:7: expected end of statement"},
		{"key_list", "PRINT 1\nKEY LIST\n", "2:1: unexpected token: KEY"},
		{"key_number", "KEY 1, \"a\"\n", "1:1: unexpected token: KEY"},
		{"key_trap", "KEY(1) ON\n", "1:1: unexpected token: KEY"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, parseErrs, semErrs, _ := transpile(tc.src)
			if errs := append(parseErrs, semErrs...); len(errs) == 0 || !strings.HasPrefix(errs[0], tc.want) {
				t.Errorf("transpile: got %q, want %q", errs, tc.want)
			}
			if _, err := vmRun(tc.src, ""); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("VM: got %v, want %q", err, tc.want)
			}
		})
	}
}
