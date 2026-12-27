package semantic

import (
	"strings"
	"testing"
)

func TestUndefinedSub(t *testing.T) {
	const sub = "SUB S (N)\nEND SUB\n"
	for _, tc := range []struct{ src, want string }{
		{"Foo 2, 3\n" + sub, "1:1: undefined SUB Foo"},
		{"Foo (2)\n" + sub, "1:1: undefined SUB Foo"},
		{"Foo\n" + sub, "1:1: undefined SUB Foo"},
		{"CALL Foo(2)\n" + sub, "1:1: undefined SUB Foo"},
		{"X = 1\nX 2\n" + sub, "2:1: undefined SUB X"},
		{"S 1, 2\n" + sub, "wrong number of arguments"},
		{"S 1\ns (2)\nCALL S(3)\n" + sub, ""},
		{"COMMON SHARED A(), B\nDIM A(5)\nDIM B AS INTEGER\n", ""},
	} {
		errs := resolveSource(t, tc.src)
		if tc.want == "" {
			if len(errs) > 0 {
				t.Errorf("%q: unexpected errors: %v", tc.src, errs)
			}
		} else if len(errs) != 1 || !strings.Contains(errs[0], tc.want) {
			t.Errorf("%q: got %v, want one error with %q", tc.src, errs, tc.want)
		}
	}
}
