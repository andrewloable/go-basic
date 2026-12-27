package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A program of the repository must have no errors: a false error of the
// semantic checks is worse than a missing one.
func TestProgramsHaveNoErrors(t *testing.T) {
	for _, dir := range []string{"examples", "testdata/bas", "testdata/programs"} {
		files, err := filepath.Glob(filepath.Join(moduleRoot(t), filepath.FromSlash(dir), "*.bas"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 0 {
			t.Errorf("no programs in %s", dir)
		}
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if _, parseErrs, semErrs, err := transpile(string(src)); len(parseErrs) > 0 || len(semErrs) > 0 || err != nil {
				t.Errorf("%s/%s: %v %v %v", dir, filepath.Base(f), parseErrs, semErrs, err)
			}
		}
	}
}

func TestBehaviourCheck(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		// The name of a SUB has no suffix, so S$ is a variable of its own.
		{name: "array_like_sub", want: "a 3 b 7 a 3", src: "DIM S$(3), S%(2,2)\nS$(1) = \"a\": S%(1,2) = 3: S$ = \"b\"\nPRINT S$(1); S%(1,2); S$\nCALL S\n" +
			"CALL T(S$())\nPRINT S%(1,2)\nSUB S\nPRINT 7\nEND SUB\nSUB T(X$())\nPRINT X$(1)\nEND SUB\n"},
		{name: "array_like_sub_implicit", want: "a 7 c", src: "S$(1) = \"a\"\nPRINT S$(1)\nCALL S\nSUB S\nPRINT 7\nDIM S$(2)\nS$(2) = \"c\"\nPRINT S$(2)\nEND SUB\n"},
		{name: "array_like_function", want: "a 5 b", src: "F$(1) = \"a\"\nPRINT F$(1); F(4); G$(1)\nFUNCTION F(X)\nF = X + 1\nEND FUNCTION\nFUNCTION G(X) AS STRING\nG = \"b\"\nEND FUNCTION\n"},
		{name: "len_of_numbers", vmSkip: "the VM does not know the size of a variable", want: "2 4 4 8 2 3", src: "DIM B(3) AS INTEGER\nA$ = \"abc\"\nPRINT LEN(A%); LEN(A&); LEN(A!); LEN(A#); LEN(B(1)); LEN(A$)\n"},
		{name: "const_hidden_by_param", want: "3 10", src: "CONST N = 10\nCALL S(1)\nPRINT N\nSUB S(N)\nN = 3\nPRINT N\nEND SUB\n"},
		{name: "large_single_literal", want: "1 2", src: "A# = 1E39\nIF A# = 1E39 THEN PRINT 1\nB! = 5\nIF B! < 1E39 THEN PRINT 2\n"},
	})
}

// Both backends give the same error for a wrong program.
func TestCheckErrorsBothBackends(t *testing.T) {
	for src, want := range map[string]string{
		"PRINT 1\nA = \"x\"\n":                   "2:1: type mismatch",
		"DIM A(3,3)\nPRINT A(1)\n":               "2:7: wrong number of subscripts",
		"CONST N = 10\nN = 3\n":                  "2:1: duplicate definition",
		"TYPE T\nX AS T\nEND TYPE\nDIM P AS T\n": "1:1: TYPE T contains itself",
		"TYPE T\nEND TYPE\nDIM P(3) AS T\n":      "1:1: TYPE T has no fields",
	} {
		_, _, semErrs, _ := transpile(src)
		if len(semErrs) != 1 || !strings.HasPrefix(semErrs[0], want) {
			t.Errorf("%q: compiled: %q, want %q", src, semErrs, want)
		}
		if _, err := vmRun(src, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: VM: %v, want %q", src, err, want)
		}
	}
}
