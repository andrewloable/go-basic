package codegen

import (
	"fmt"
	"maps"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Order of evaluation
//
// BASIC evaluates operands from left to right. Go does that only for calls: in
// X + F(&X) + X it may read X before or after the call. So in an expression with
// a call that can change a variable, the variable is read by a call too:
//
//	func() float32 { return X }() + F(&X) + func() float32 { return X }()
// ---------------------------------------------------------------------------

// orderScope prepares the generation of e, a statement, an expression or a
// slice: until the returned function is called, operand knows the variables that
// the calls in e can change. Inside another scope it does nothing.
func (g *CodeGenerator) orderScope(e any) (end func()) {
	if g.changed != nil || g.program == nil {
		return func() {}
	}
	if g.changed = g.changedBy(e); g.changed == nil {
		return func() {}
	}
	return func() { g.changed = nil }
}

// value returns the Go code of the expression e, evaluated in its turn.
func (g *CodeGenerator) value(e ast.Expression) string { return g.operand(e, g.emitExpr(e)) }

// isBlock reports whether stmt has a body or sets its own orderScope.
func isBlock(stmt ast.Statement) bool {
	switch stmt.(type) {
	case *ast.IfStatement, *ast.ForStatement, *ast.WhileStatement, *ast.DoLoopStatement, *ast.SelectCaseStatement, *ast.LetStatement:
		return true
	}
	return isProcedure(stmt)
}

// operand returns s, the Go code of the operand e, so that it is evaluated in
// its turn.
func (g *CodeGenerator) operand(e ast.Expression, s string) string {
	if g.changed == nil || !g.isVariable(stripGroup(e)) {
		return s
	}
	changes := false
	walkNodes(e, func(n any) bool {
		if v, ok := n.(ast.Expression); ok {
			changes = changes || g.changed[g.storedName(v)]
		}
		return !changes
	})
	if !changes {
		return s
	}
	return fmt.Sprintf("func() %s { return %s }()", g.goTypeForExpr(e), s)
}

// storedName returns the Go name of the variable or array that e is or is a part
// of, or "".
func (g *CodeGenerator) storedName(e ast.Expression) string {
	switch e := e.(type) {
	case *ast.Identifier:
		return mangleName(e.Name + e.TypeSuffix)
	case *ast.ArrayAccess:
		return g.arrayName(e.Name + e.TypeSuffix)
	case *ast.FieldAccessExpression:
		return g.storedName(e.Object)
	case *ast.GroupExpr:
		return g.storedName(e.Inner)
	}
	return ""
}

// calledProc returns the upper-cased name of the procedure that n calls, and the
// arguments, or "".
func (g *CodeGenerator) calledProc(n any) (string, []ast.Expression) {
	name, args := callOf(n)
	if id, ok := n.(*ast.Identifier); ok {
		name = id.Name + id.TypeSuffix // a FUNCTION without arguments
	}
	if name == "" || !g.isFuncName(name) {
		return "", nil
	}
	if declared, _ := g.function(name); declared != "" {
		name = declared
	}
	return strings.ToUpper(name), args
}

// addCallChanges adds the variables that the call n changes: those of the main
// program that the procedure changes to globals, and the arguments by reference
// to names.
func (g *CodeGenerator) addCallChanges(n any, globals, names map[string]bool) {
	proc, args := g.calledProc(n)
	if proc == "" {
		return
	}
	maps.Copy(globals, g.procChanges[proc])
	for i, p := range g.paramsOf[proc] {
		if i < len(args) && (p.IsArray || g.byRef[proc][mangleName(p.Name)]) {
			if name := g.storedName(args[i]); name != "" {
				names[name] = true
			}
		}
	}
}

// changedBy returns the variables that the calls in e can change, or nil.
func (g *CodeGenerator) changedBy(e any) map[string]bool {
	if g.procChanges == nil {
		g.collectChanges()
	}
	if len(g.procChanges) == 0 {
		return nil // no procedures
	}
	names, calls := make(map[string]bool), false
	walkNodes(e, func(n any) bool {
		proc, _ := g.calledProc(n)
		calls = calls || proc != ""
		g.addCallChanges(n, names, names)
		return true
	})
	if calls && g.handlers != nil { // an error in the procedure runs the ON ERROR code
		maps.Copy(names, g.mainStores)
	}
	if len(names) == 0 {
		return nil
	}
	// A parameter can be another name of any of these variables.
	params := make(map[string]bool)
	maps.Copy(params, g.paramsByRef)
	for _, p := range g.procParams {
		if p.IsArray {
			params[g.arrayName(p.Name)] = true
		}
	}
	for name := range params {
		if names[name] {
			maps.Copy(names, g.packageVarSet)
			break
		}
	}
	maps.Copy(names, params)
	return names
}

// collectChanges fills g.procChanges for all procedures: the Go names of the
// package-level variables that a procedure, or one that it calls, can change.
func (g *CodeGenerator) collectChanges() {
	g.procChanges = make(map[string]map[string]bool)
	g.procStores = make(map[string]map[string]bool)
	bodies := make(map[string][]ast.Statement)
	visible := make(map[string]map[string]bool)
	add := func(name string, params []ast.Parameter, body []ast.Statement, isDefFn bool) {
		name = strings.ToUpper(name)
		shared := make(map[string]bool)
		for _, stmt := range body {
			if s, ok := stmt.(*ast.ScopeStatement); ok && s.Modifier == "SHARED" {
				for i := range s.Variables {
					shared[g.scopeName(s, i)] = true
				}
			}
		}
		seen := make(map[string]bool)
		for v := range g.packageVarSet {
			seen[v] = isDefFn || shared[v] || !g.mainOnly[v]
		}
		for _, p := range params {
			if p.IsArray {
				delete(seen, g.arrayName(p.Name))
			} else {
				delete(seen, mangleName(p.Name))
			}
		}
		g.procChanges[name], bodies[name], visible[name] = make(map[string]bool), body, seen
	}
	for _, stmt := range g.program.Statements {
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			if !s.IsForward {
				add(s.Name, s.Params, s.Body, false)
			}
		case *ast.FunctionDeclaration:
			if !s.IsForward {
				add(s.Name, s.Params, s.Body, false)
			}
		case *ast.DefFnDeclaration:
			body := s.Body
			if s.SingleLineExpr != nil { // only its calls matter
				body = []ast.Statement{&ast.PrintStatement{Expressions: []ast.Expression{s.SingleLineExpr}}}
			}
			add(s.Name, s.Params, body, true)
		}
	}
	for changed := true; changed; {
		changed = false
		for name, body := range bodies {
			changes, names := g.procChanges[name], make(map[string]bool)
			before := len(changes)
			g.addStores(body, changes, names)
			g.procStores[name] = names
			for v := range names {
				if visible[name][v] {
					changes[v] = true
				}
			}
			changed = changed || len(changes) > before
		}
	}
	g.mainStores = make(map[string]bool)
	for _, stmt := range g.program.Statements {
		if !isProcedure(stmt) {
			g.addStores([]ast.Statement{stmt}, g.mainStores, g.mainStores)
		}
	}
}

// addStores adds the variables that body stores to names, and those that its
// calls change as addCallChanges does.
func (g *CodeGenerator) addStores(body []ast.Statement, globals, names map[string]bool) {
	walkNodes(body, func(n any) bool {
		for _, target := range storeTargets(n) {
			names[g.storedName(target)] = true
		}
		switch s := n.(type) {
		case *ast.ArrayAssignment:
			names[g.storedName(s.Array)] = true
		case *ast.RedimStatement:
			for _, d := range s.Declarations {
				names[g.declName(d)] = true
			}
		case *ast.EraseStatement:
			for _, array := range s.Names {
				names[g.arrayName(array)] = true
			}
		}
		g.addCallChanges(n, globals, names)
		return true
	})
}
