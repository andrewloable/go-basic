package codegen

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
	"github.com/andrewloable/go-basic/internal/semantic"
)

func TestGotoIntoBlock(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"for", "GOTO L\nFOR I = 1 TO 2\nL:\nPRINT I\nNEXT\n", "line 1: GOTO L jumps into a FOR block"},
		{"if", "PRINT\nGOTO L\nIF A = 1 THEN\nL:\nPRINT 1\nEND IF\n", "line 2: GOTO L jumps into an IF block"},
		{"if_other_branch", "IF A = 1 THEN\nL:\nPRINT 1\nELSE\nGOTO L\nEND IF\n", "line 5: GOTO L jumps into an IF block"},
		{"do", "GOTO L\nDO\nL:\nLOOP UNTIL A = 0\n", "line 1: GOTO L jumps into a DO block"},
		{"while", "GOTO L\nWHILE A = 1\nL:\nWEND\n", "line 1: GOTO L jumps into a WHILE block"},
		{"select", "GOTO L\nSELECT CASE A\nCASE 1\nL:\nPRINT 1\nEND SELECT\n", "line 1: GOTO L jumps into a SELECT block"},
		{"case_else", "GOTO L\nSELECT CASE A\nCASE ELSE\nL:\nPRINT 1\nEND SELECT\n", "line 1: GOTO L jumps into a SELECT block"},
		{"on_goto", "TOP:\nON A GOTO TOP, L\nFOR I = 1 TO 2\nL:\nNEXT\n", "line 2: GOTO L jumps into a FOR block"},
		{"outermost_new_block", "FOR I = 1 TO 2\nGOTO L\nWHILE A = 1\nIF A = 1 THEN\nL:\nPRINT 1\nEND IF\nWEND\nNEXT\n", "line 2: GOTO L jumps into a WHILE block"},
		{"in_sub", "CALL S\nSUB S\nGOTO L\nDO\nL:\nLOOP UNTIL A = 0\nEND SUB\n", "line 3: GOTO L jumps into a DO block"},
		{"on_error", "ON ERROR GOTO H\nIF A = 1 THEN\nH:\nPRINT 1\nEND IF\n", "line 1: ON ERROR GOTO H jumps into an IF block"},

		{"same_block", "FOR I = 1 TO 2\nL:\nA = A + 1\nIF A < 3 THEN GOTO L\nNEXT\n", ""},
		{"forward_in_block", "DO\nIF A = 0 THEN GOTO L\nPRINT 1\nL:\nLOOP UNTIL A = 0\n", ""},
		{"out_of_block", "FOR I = 1 TO 2\nGOTO L\nNEXT\nL:\nPRINT 1\n", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			prog := parser.New(lexer.New(tc.src)).ParseProgram()
			table, _ := semantic.NewResolver(prog).Resolve()
			_, err := New().Generate(prog, table)
			if tc.want == "" {
				if err != nil {
					t.Errorf("unexpected error %v", err)
				}
				return
			}
			if err == nil || !strings.HasPrefix(err.Error(), tc.want+": not supported") {
				t.Errorf("got error %v, want %q", err, tc.want)
			}
		})
	}
}
