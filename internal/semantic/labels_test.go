package semantic

import (
	"strings"
	"testing"
)

func TestLabelScopes(t *testing.T) {
	const handler = "END\nH:\nPRINT 1\n"
	for name, c := range map[string]struct{ src, want string }{
		"duplicate label":       {"L:\nPRINT 1\nl:\n", "3:1: duplicate label"},
		"duplicate number":      {"10 PRINT 1\n10 PRINT 2\n", "2:1: duplicate label"},
		"duplicate in block":    {"L:\nIF 1 THEN\nL:\nEND IF\n", "3:1: duplicate label"},
		"duplicate in sub":      {"SUB S\nL:\nL:\nEND SUB\n", "3:1: duplicate label"},
		"same label in subs":    {"SUB A\nL:\nGOTO L\nEND SUB\nSUB B\nL:\nGOTO L\nEND SUB\nL:\nGOTO L\n", ""},
		"goto sub to main":      {"L:\nSUB S\nGOTO L\nEND SUB\n", "3:1: undefined label"},
		"goto main to sub":      {"GOTO L\nSUB S\nL:\nEND SUB\n", "1:1: undefined label"},
		"gosub sub to main":     {"L:\nSUB S\nGOSUB L\nEND SUB\n", "3:1: undefined label"},
		"on goto sub to main":   {"L:\nSUB S\nON 1 GOTO L\nEND SUB\n", "3:1: undefined label"},
		"resume in sub":         {"L:\nSUB S\nRESUME L\nEND SUB\n", "3:1: undefined label"},
		"goto function to main": {"L:\nFUNCTION F(X)\nGOTO L\nEND FUNCTION\n", "3:1: undefined label"},
		"goto after sub":        {"SUB S\nEND SUB\nL:\nGOTO L\n", ""},
		"on error in sub":       {"SUB S\nON ERROR GOTO H\nEND SUB\n" + handler, ""},
		"on error to sub label": {"SUB S\nON ERROR GOTO H\nH:\nEND SUB\n", "2:1: undefined label"},
		"restore in sub":        {"SUB S\nRESTORE D\nEND SUB\nD:\nDATA 1\n", ""},
		"restore to sub":        {"RESTORE D\nSUB S\nD:\nDATA 1\nEND SUB\n", ""},
		"restore undefined":     {"RESTORE D\n", "1:1: undefined label"},
		"number before case":    {"GOTO 30\nSELECT CASE 1\n30 CASE 1\nEND SELECT\n", "1:1: undefined label"},
	} {
		t.Run(name, func(t *testing.T) {
			errs := resolveSource(t, c.src)
			if c.want == "" {
				if len(errs) > 0 {
					t.Errorf("unexpected errors: %v", errs)
				}
			} else if len(errs) != 1 || !strings.HasPrefix(errs[0], c.want) {
				t.Errorf("got %q, want %q", errs, c.want)
			}
		})
	}
}
