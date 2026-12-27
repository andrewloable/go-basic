package semantic

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// notChecked lists the statements that checker.statement does not handle, with
// the reason.
var notChecked = map[string]string{
	"BeepStatement":        "no arguments",
	"ClearStatement":       "the parser drops the arguments",
	"DataStatement":        "only literals",
	"DefTypeStatement":     "only letters",
	"EndStatement":         "no arguments",
	"EraseStatement":       "only names of arrays",
	"ExitStatement":        "checked by the parser",
	"FunctionDeclaration":  "see checker.procedure",
	"GosubStatement":       "only a label, checked by the Resolver",
	"GotoStatement":        "only a label, checked by the Resolver",
	"LabelStatement":       "only a label",
	"LineNumberStatement":  "only a number",
	"OnErrorGotoStatement": "only a label, checked by the Resolver",
	"OptionBaseStatement":  "checked by the parser",
	"Program":              "the root, see check",
	"RemStatement":         "a comment",
	"RestoreStatement":     "only a label, checked by the Resolver",
	"ResumeStatement":      "only a label, checked by the Resolver",
	"ReturnStatement":      "no arguments",
	"StopStatement":        "no arguments",
	"SubDeclaration":       "see checker.procedure",
	"SystemStatement":      "no arguments",
}

// parseFiles parses the Go files that match pattern, without the tests.
func parseFiles(t *testing.T, pattern string) []*ast.File {
	t.Helper()
	names, err := filepath.Glob(pattern)
	if err != nil || len(names) == 0 {
		t.Fatalf("no files %s (err %v)", pattern, err)
	}
	var files []*ast.File
	for _, name := range names {
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	return files
}

// Every statement of the AST is checked, or is in notChecked.
func TestAllStatementsAreChecked(t *testing.T) {
	handled := make(map[string]bool)
	for _, f := range parseFiles(t, "check_statements.go") {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "statement" {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if clause, ok := n.(*ast.CaseClause); ok {
					for _, e := range clause.List {
						if star, ok := e.(*ast.StarExpr); ok {
							handled[star.X.(*ast.SelectorExpr).Sel.Name] = true
						}
					}
				}
				return true
			})
		}
	}
	statements := make(map[string]bool)
	for _, f := range parseFiles(t, "../ast/*.go") {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "statementNode" {
				statements[fn.Recv.List[0].Type.(*ast.StarExpr).X.(*ast.Ident).Name] = true
			}
		}
	}
	if len(statements) < 50 || len(handled) < 50 {
		t.Fatalf("found only %d statements and %d cases", len(statements), len(handled))
	}
	for name := range statements {
		if handled[name] == (notChecked[name] != "") {
			t.Errorf("%s: handled by checker.statement: %v, reason in notChecked: %q", name, handled[name], notChecked[name])
		}
	}
	for name := range notChecked {
		if !statements[name] {
			t.Errorf("notChecked: there is no statement %s", name)
		}
	}
}
