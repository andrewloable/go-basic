package codegen

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

// Only a loop without a body gets rt.LoopYield().
func TestLoopYieldOnlyInEmptyLoop(t *testing.T) {
	cond := &ast.NumberLiteral{Value: 1, NumType: ast.NumInt}
	body := []ast.Statement{&ast.IncrStatement{Variable: &ast.Identifier{Name: "x"}}}
	fna := &ast.DefFnDeclaration{Name: "FNA", SingleLineExpr: cond}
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
		{"empty_until", &ast.DoLoopStatement{Condition: cond, IsUntil: true}, true},
		{"empty_do_while", &ast.DoLoopStatement{Condition: cond, TestAtTop: true}, true},
		{"empty_while", &ast.WhileStatement{Condition: cond}, true},
		{"empty_while_numbered", &ast.WhileStatement{Condition: cond, Body: []ast.Statement{&ast.LineNumberStatement{Number: 20}}}, true},
		{"empty_while_fn", &ast.WhileStatement{Condition: &ast.FunctionCall{Name: "FNA"}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := generate(t, []ast.Statement{fna, tt.stmt})
			if got := strings.Contains(out, "rt.LoopYield()"); got != tt.want {
				t.Errorf("LoopYield present = %v, want %v:\n%s", got, tt.want, out)
			}
		})
	}
}
