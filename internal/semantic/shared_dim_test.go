package semantic

import (
	"strings"
	"testing"
)

// A SHARED in a procedure is not a DIM of the variable of the main program.
func TestSharedBeforeDim(t *testing.T) {
	const sub = "SUB S\nSHARED P\nP = 1\nEND SUB\n"
	for _, tc := range []struct{ src, want string }{
		{sub + "DIM P AS INTEGER\n", ""},
		{"DIM P AS INTEGER\n" + sub, ""},
		{sub + "DIM P AS INTEGER\nDIM P AS INTEGER\n", "duplicate DIM"},
		{"SUB S\nSHARED P\nDIM P AS INTEGER\nEND SUB\n", "duplicate DIM"},
	} {
		errs := resolveSource(t, tc.src)
		if tc.want == "" && len(errs) > 0 || tc.want != "" && (len(errs) != 1 || !strings.Contains(errs[0], tc.want)) {
			t.Errorf("%q: got %v, want %q", tc.src, errs, tc.want)
		}
	}
}
