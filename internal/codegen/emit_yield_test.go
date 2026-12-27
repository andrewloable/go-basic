package codegen

import (
	"strings"
	"testing"

	"github.com/loabletech/go-basic/internal/ast"
)

// Only a DO/LOOP without condition and body gets rt.LoopYield().
func TestLoopYieldOnlyInEmptyLoop(t *testing.T) {
	cond := &ast.NumberLiteral{Value: 1, NumType: ast.NumInt}
	body := []ast.Statement{&ast.IncrStatement{Variable: &ast.Identifier{Name: "x"}}}
	tests := []struct {
		name string
		stmt ast.Statement
		want bool
	}{
		{"empty_do", &ast.DoLoopStatement{}, true},
		{"comment_do", &ast.DoLoopStatement{Body: []ast.Statement{&ast.RemStatement{}}}, true},
		{"do_body", &ast.DoLoopStatement{Body: body}, false},
		{"do_while_top", &ast.DoLoopStatement{Condition: cond, TestAtTop: true, Body: body}, false},
		{"do_until_bottom", &ast.DoLoopStatement{Condition: cond, IsUntil: true, Body: body}, false},
		{"while", &ast.WhileStatement{Condition: cond, Body: body}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := generate(t, []ast.Statement{tt.stmt})
			if got := strings.Contains(out, "rt.LoopYield()"); got != tt.want {
				t.Errorf("LoopYield present = %v, want %v:\n%s", got, tt.want, out)
			}
		})
	}
}
