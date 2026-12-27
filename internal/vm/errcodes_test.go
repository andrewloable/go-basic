package vm

import (
	"path/filepath"
	"strings"
	"testing"
)

// The error checks of the runtime functions that the VM shares with the
// generated programs.
func TestVMErrCodes(t *testing.T) {
	file := `"` + filepath.Join(t.TempDir(), "f.txt") + `"`
	for _, tc := range []struct{ name, src, want string }{
		{"return", "RETURN\n", "RETURN without GOSUB"},
		{"power_zero", "PRINT 0 ^ -1\n", "Error 11"},
		{"power_overflow", "PRINT 10 ^ 400\n", "Error 6"},
		{"space", "PRINT SPACE$(-1)\n", "Error 5"},
		{"mid_length", "PRINT MID$(\"abc\", 1, -1)\n", "Error 5"},
		{"on_goto", "ON -1 GOTO L\nL:\n", "Error 5"},
		{"print_using", "PRINT USING \"\"; 1\n", "Error 5"},
		{"file_0", "OPEN " + file + " FOR OUTPUT AS #0\n", "Error 52"},
		{"eof_output", "OPEN " + file + " FOR OUTPUT AS #1\nPRINT EOF(1)\n", "Error 54"},
		{"read_text", "READ A\nDATA abc\n", "Error 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := runSource(t, tc.src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %v, want %q", err, tc.want)
			}
		})
	}
	out, err := runSource(t, "OPEN "+file+" FOR OUTPUT AS #1\nPRINT #1, 1; 2\nCLOSE\nOPEN "+file+
		" FOR INPUT AS #1\nINPUT #1, A, B\nPRINT A; B; MID$(\"abc\", 2)\n")
	if got := strings.Join(strings.Fields(out), " "); err != nil || got != "1 2 bc" {
		t.Errorf("got %q, %v; want \"1 2 bc\"", got, err)
	}
}
