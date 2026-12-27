package codegen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// GOSUB / RETURN
//
// Every GOSUB target becomes a Go closure, declared at the top of the function
// that contains it. GOSUB is a call of the closure and RETURN is a Go return,
// so the Go call stack gives nesting and recursion, and a GOSUB may stand
// inside any block. The closures share the variables of the function.
//
// The normal flow of the function still contains the statements of the
// subroutine, because a BASIC program can also fall or GOTO into it. A RETURN
// that is reached that way is an error, as in BASIC. Labels cannot clash: in
// Go the labels of a closure are separate from those of the outer function.
// ---------------------------------------------------------------------------

// gosubRegion is the part of a body that runs when a label is called.
type gosubRegion struct {
	target     string          // label as written in the source
	fn         string          // name of the Go closure
	stmts      []ast.Statement // reachable top-level statements, in source order
	labels     map[string]bool // upper-cased labels defined in stmts
	errorLabel string          // ON ERROR handler that is active at the label
}

// gosubScope holds the GOSUB state of the Go function being generated.
type gosubScope struct {
	regions  []*gosubRegion
	byTarget map[string]*gosubRegion // by upper-cased label
	current  *gosubRegion            // closure being emitted; nil in the normal flow
	exitType string                  // "SUB" or "FUNCTION" when a closure contains EXIT SUB/FUNCTION
}

// childBlocks returns the statement lists nested directly in stmt.
// Procedure declarations are separate scopes and are not entered.
func childBlocks(stmt ast.Statement) [][]ast.Statement {
	switch s := stmt.(type) {
	case *ast.IfStatement:
		blocks := [][]ast.Statement{s.ThenBlock}
		for _, c := range s.ElseIfClauses {
			blocks = append(blocks, c.Body)
		}
		return append(blocks, s.ElseBlock)
	case *ast.ForStatement:
		return [][]ast.Statement{s.Body}
	case *ast.WhileStatement:
		return [][]ast.Statement{s.Body}
	case *ast.DoLoopStatement:
		return [][]ast.Statement{s.Body}
	case *ast.SelectCaseStatement:
		var blocks [][]ast.Statement
		for _, c := range s.Cases {
			blocks = append(blocks, c.Body)
		}
		return append(blocks, s.ElseBlock)
	}
	return nil
}

// walkStatement calls visit for stmt and for every statement nested in it.
func walkStatement(stmt ast.Statement, visit func(ast.Statement)) {
	visit(stmt)
	for _, block := range childBlocks(stmt) {
		for _, child := range block {
			walkStatement(child, visit)
		}
	}
}

// labelKey returns the upper-cased name of a label or line number statement,
// or "" for other statements.
func labelKey(stmt ast.Statement) string {
	switch s := stmt.(type) {
	case *ast.LabelStatement:
		return strings.ToUpper(s.Name)
	case *ast.LineNumberStatement:
		return fmt.Sprintf("%d", s.Number)
	}
	return ""
}

// endsFlow reports whether control never passes from stmt to the next statement.
func endsFlow(stmt ast.Statement) bool {
	switch s := stmt.(type) {
	case *ast.ReturnStatement, *ast.GotoStatement, *ast.EndStatement, *ast.StopStatement, *ast.SystemStatement:
		return true
	case *ast.ResumeStatement:
		return s.Type != "" && s.Type != "NEXT"
	case *ast.ExitStatement:
		t := strings.ToUpper(s.ExitType)
		return t == "SUB" || t == "FUNCTION" || t == "DEF"
	}
	return false
}

// fail records the first error of the generation; Generate returns it.
func (g *CodeGenerator) fail(line int, format string, args ...any) {
	if g.err == nil {
		g.err = fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
	}
}

// newGosubScope finds the GOSUB targets of one function body and their regions.
func (g *CodeGenerator) newGosubScope(body []ast.Statement) *gosubScope {
	scope := &gosubScope{byTarget: make(map[string]*gosubRegion)}

	// labelAt maps each label to the top-level statement that is or contains it.
	labelAt := make(map[string]int)
	for i, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			if key := labelKey(s); key != "" {
				labelAt[key] = i
			}
		})
	}

	addTarget := func(line int, target string) {
		key := strings.ToUpper(target)
		if scope.byTarget[key] != nil {
			return
		}
		start, ok := labelAt[key]
		if !ok || labelKey(body[start]) != key {
			g.fail(line, "GOSUB %s: no such label at the top level of this program part", target)
			return
		}
		// Label names cannot start with a digit, so the two kinds stay distinct.
		name := g.labelName(target)
		if n, isLabel := strings.CutPrefix(name, "label_"); isLabel {
			name = n
		} else {
			name = strings.TrimPrefix(name, "line_")
		}
		r := &gosubRegion{target: target, fn: "gosub_" + name, labels: make(map[string]bool)}
		g.fillRegion(r, body, start, labelAt)
		scope.byTarget[key] = r
		scope.regions = append(scope.regions, r)
	}
	for _, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			switch s := s.(type) {
			case *ast.GosubStatement:
				addTarget(s.BasePos.Line, s.Target)
			case *ast.OnComputedGosubStatement:
				for _, t := range s.Targets {
					addTarget(s.BasePos.Line, t)
				}
			}
		})
	}

	for _, r := range scope.regions {
		for _, stmt := range r.stmts {
			walkStatement(stmt, func(s ast.Statement) {
				if key := labelKey(s); key != "" {
					r.labels[key] = true
				}
				if e, ok := s.(*ast.ExitStatement); ok {
					if t := strings.ToUpper(e.ExitType); t == "SUB" || t == "FUNCTION" {
						scope.exitType = t
					}
				}
			})
		}
	}
	return scope
}

// fillRegion sets r.stmts to the top-level statements that can run after a
// GOSUB to body[start]: it follows the flow to the first top-level RETURN and
// every GOTO on the way. A GOTO to a label before start cannot be translated.
func (g *CodeGenerator) fillRegion(r *gosubRegion, body []ast.Statement, start int, labelAt map[string]int) {
	reached := make([]bool, len(body))
	todo := []int{start}
	jump := func(line int, kind, target string) {
		i, ok := labelAt[strings.ToUpper(target)]
		if !ok {
			return // undefined label: reported by the semantic phase
		}
		if i < start {
			g.fail(line, "%s %s leaves GOSUB %s: not supported", kind, target, r.target)
			return
		}
		todo = append(todo, i)
	}
	for len(todo) > 0 {
		i := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for ; i < len(body) && !reached[i]; i++ {
			reached[i] = true
			walkStatement(body[i], func(s ast.Statement) {
				switch s := s.(type) {
				case *ast.GotoStatement:
					jump(s.BasePos.Line, "GOTO", s.Target)
				case *ast.OnComputedGotoStatement:
					for _, t := range s.Targets {
						jump(s.BasePos.Line, "GOTO", t)
					}
				case *ast.ResumeStatement:
					if s.Type != "" && s.Type != "NEXT" {
						jump(s.BasePos.Line, "RESUME", s.Type)
					}
				}
			})
			if endsFlow(body[i]) {
				break
			}
		}
	}
	for i, stmt := range body {
		if reached[i] {
			r.stmts = append(r.stmts, stmt)
		}
	}
}

// emitBody emits the statements of one Go function, preceded by the closures
// for its GOSUB targets. Procedure declarations go to funcBuf.
func (g *CodeGenerator) emitBody(body []ast.Statement) {
	outer := g.gosubs
	g.gosubs = g.newGosubScope(body)
	defer func() { g.gosubs = outer }()

	// The normal flow is generated first, so that the state that depends on
	// the source order (FIELD definitions, active error handler) is known.
	before := g.buf
	g.buf = bytes.Buffer{}
	for _, stmt := range body {
		switch stmt.(type) {
		case *ast.SubDeclaration, *ast.FunctionDeclaration, *ast.DefFnDeclaration:
			g.emitTopLevelDecl(stmt)
			continue
		}
		if r := g.gosubs.byTarget[labelKey(stmt)]; r != nil {
			r.errorLabel = g.onErrorLabel
		}
		g.emitStatement(stmt)
	}
	flow := g.buf
	g.buf = before

	g.emitGosubClosures()
	g.buf.Write(flow.Bytes())
}

func (g *CodeGenerator) emitGosubClosures() {
	regions := g.gosubs.regions
	if len(regions) == 0 {
		return
	}
	names := make([]string, len(regions))
	for i, r := range regions {
		names[i] = r.fn
	}
	g.writeLinef("var %s func()", strings.Join(names, ", "))
	if g.gosubs.exitType != "" {
		g.writeLinef("var gosubExit bool // set by EXIT %s in a subroutine", g.gosubs.exitType)
	}
	savedErrorLabel, savedFields := g.onErrorLabel, g.fieldDefs
	for _, r := range regions {
		g.gosubs.current = r
		g.onErrorLabel = r.errorLabel
		g.writeLinef("%s = func() {", r.fn)
		g.indent++
		for _, stmt := range r.stmts {
			if _, isType := stmt.(*ast.TypeBlockStatement); isType {
				continue // package level; already emitted by the normal flow
			}
			g.emitStatement(stmt)
		}
		g.indent--
		g.writeLine("}")
		g.fieldDefs = savedFields // the normal flow registered these already
	}
	g.gosubs.current = nil
	g.onErrorLabel = savedErrorLabel
	for _, name := range names {
		g.writeLinef("_ = %s", name)
	}
}

// inGosub reports whether a GOSUB closure is being emitted.
func (g *CodeGenerator) inGosub() bool {
	return g.gosubs != nil && g.gosubs.current != nil
}

// hasGoLabel reports whether the closure of r contains the Go label name.
func (r *gosubRegion) hasGoLabel(g *CodeGenerator, name string) bool {
	for key := range r.labels {
		if strings.EqualFold(g.labelName(key), name) {
			return true
		}
	}
	return false
}

// gosubCall returns the Go call for a GOSUB target.
func (g *CodeGenerator) gosubCall(target string) string {
	if r := g.gosubs.byTarget[strings.ToUpper(target)]; r != nil {
		return r.fn + "()"
	}
	return "// GOSUB " + target + ": unknown label" // Generate returns an error
}

// emitGosubExitCheck passes an EXIT SUB/FUNCTION that ran inside a subroutine
// on to the caller of that subroutine.
func (g *CodeGenerator) emitGosubExitCheck() {
	if g.gosubs.exitType == "" {
		return
	}
	g.writeLine("if gosubExit {")
	g.indent++
	g.emitExit(&ast.ExitStatement{ExitType: g.gosubs.exitType})
	g.indent--
	g.writeLine("}")
}

func (g *CodeGenerator) emitGosub(s *ast.GosubStatement) {
	g.writeLine(g.gosubCall(s.Target))
	g.emitGosubExitCheck()
}

// emitOnComputedGosub emits ON expr GOSUB t1, t2, ... as a switch with one
// call per target. A value without a target does nothing.
func (g *CodeGenerator) emitOnComputedGosub(s *ast.OnComputedGosubStatement) {
	g.writeLinef("switch _on_idx := int(%s); _on_idx {", g.emitExpr(s.Expr))
	for i, t := range s.Targets {
		g.writeLinef("case %d:", i+1)
		g.indent++
		g.writeLine(g.gosubCall(t))
		g.indent--
	}
	g.writeLine("}")
	g.emitGosubExitCheck()
}

func (g *CodeGenerator) emitReturn(_ *ast.ReturnStatement) {
	if g.inGosub() {
		g.writeLine("return // RETURN")
		return
	}
	g.writeLine("panic(\"RETURN without GOSUB\")")
}
