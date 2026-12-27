package codegen

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// ON ERROR GOTO / RESUME
//
// A handler is a label of the main program. It becomes a Go closure, as the
// target of a GOSUB does, that returns what its RESUME asks for. The closures
// are package-level variables: ON ERROR GOTO stores one in errState at run
// time, and an error in any procedure can call it.
//
// In a program with a handler, each statement that can fail is wrapped in
// errState.Trap, which calls the handler and repeats the statement for RESUME.
// For a block statement only the header (condition, bounds) is wrapped, and
// RESUME NEXT after an error in the header skips the block.
//
// RESUME label becomes a goto after the failing statement. If the label is in
// another Go function, Trap unwinds the Go stack to the innermost active GOSUB
// whose region has the label: there the statement or GOSUB that was running is
// wrapped in Trap or rt.Gosub, and a goto after it continues at the label. If no
// active GOSUB has the label, rt.RunResumable around the main program continues
// there. The GOSUBs that were called later are forgotten; Go has no other way out
// of a function. That matters only if a RETURN follows, so the regions of all
// subroutines contain the statements at a RESUME label that can reach a RETURN. RETURN in a handler unwinds in the same way.
//
// A RESUME in a subroutine that the handler calls unwinds to the handler.
//
// GOTO in a handler does not leave the closure: the statements at its target
// are part of the region. So the program stays "in the handler" until a RESUME,
// and a new error is fatal, as in BASIC.
// ---------------------------------------------------------------------------

// handlerSet holds the ON ERROR GOTO handlers of a program.
type handlerSet struct {
	regions  []*gosubRegion
	byTarget map[string]*gosubRegion // by upper-cased label
	labels   []string                // targets of RESUME label; label i has the number i+1
	returns  bool                    // a handler contains RETURN
	lines    bool                    // the program uses ERL
}

// labelNumber returns the number of a RESUME label, or 0 if it is unknown.
func (h *handlerSet) labelNumber(target string) int {
	for i, l := range h.labels {
		if strings.EqualFold(l, target) {
			return i + 1
		}
	}
	return 0
}

// goStatement is a line of Go code in the place of a BASIC statement.
type goStatement struct {
	ast.Statement
	code string
}

// collectHandlers finds the ON ERROR GOTO handlers of the program.
func (g *CodeGenerator) collectHandlers(program []ast.Statement) {
	var targets []*ast.OnErrorGotoStatement
	walkNodes(program, func(n any) bool { // also in procedures
		if s, ok := n.(*ast.OnErrorGotoStatement); ok && s.Target != "0" && s.Target != "" {
			targets = append(targets, s)
		}
		return true
	})
	if len(targets) == 0 {
		return
	}
	g.needErrState = true
	g.trapping = true
	h := &handlerSet{byTarget: make(map[string]*gosubRegion)}
	g.handlers = h

	labelAt := labelPositions(program)
	topLevel := func(target string) bool {
		i, ok := labelAt[strings.ToUpper(target)]
		return !ok || labelKey(program[i]) == strings.ToUpper(target) // the semantic phase reports unknown labels
	}
	g.checkJumps(program) // its messages are more exact than those below
	addLabel := func(s *ast.ResumeStatement) {
		if s.Type == "" || s.Type == "NEXT" || h.labelNumber(s.Type) != 0 {
			return
		}
		if !topLevel(s.Type) {
			g.fail(s.BasePos, "RESUME %s: the label is inside a block: not supported", s.Type)
		}
		h.labels = append(h.labels, s.Type)
	}
	for _, s := range targets {
		key := strings.ToUpper(s.Target)
		start, ok := labelAt[key]
		if !ok || h.byTarget[key] != nil {
			continue
		}
		if !topLevel(s.Target) {
			g.fail(s.BasePos, "ON ERROR GOTO %s: the label is inside a block: not supported", s.Target)
			continue
		}
		r := &gosubRegion{target: s.Target, fn: g.closureName("errh_", s.Target), isHandler: true}
		g.fillRegion(r, program, labelAt, start)
		h.byTarget[key] = r
		h.regions = append(h.regions, r)
		for _, stmt := range r.stmts {
			walkStatement(stmt, func(s ast.Statement) {
				switch s := s.(type) {
				case *ast.ReturnStatement:
					h.returns = true
				case *ast.ResumeStatement:
					addLabel(s)
				}
			})
		}
	}
	for _, stmt := range program { // RESUME in a subroutine that a handler calls
		walkStatement(stmt, func(s ast.Statement) {
			if s, ok := s.(*ast.ResumeStatement); ok {
				addLabel(s)
			}
		})
	}
	walkNodes(program, func(n any) bool {
		switch n := n.(type) {
		case *ast.Identifier:
			h.lines = h.lines || strings.EqualFold(n.Name+n.TypeSuffix, "ERL")
		case *ast.FunctionCall:
			h.lines = h.lines || strings.EqualFold(n.Name, "ERL")
		}
		return !h.lines
	})
}

// handlerDecls returns the declarations of the handler closures.
func (g *CodeGenerator) handlerDecls() string {
	if g.handlers == nil {
		return ""
	}
	var out strings.Builder
	for _, r := range g.handlers.regions {
		fmt.Fprintf(&out, "var %s func() int // ON ERROR GOTO %s\n", r.fn, r.target)
	}
	return out.String()
}

// emitKeepLine makes the Go function that is being emitted restore the line for ERL
// when it returns: the statement that called it can fail afterwards.
func (g *CodeGenerator) emitKeepLine(body []ast.Statement) {
	g.lastLine = 0
	if g.handlers == nil || !g.handlers.lines {
		return
	}
	numbered := false
	for _, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			if _, ok := s.(*ast.LineNumberStatement); ok {
				numbered = true
			}
		})
	}
	if numbered {
		g.writeLine("defer func(line int) { errState.Line = line }(errState.Line)")
	}
}

// emitHandlers emits the handler closures. They belong to the main program,
// whose variables they use.
func (g *CodeGenerator) emitHandlers() {
	if g.handlers == nil {
		return
	}
	g.trapping = false // an error in a handler is fatal
	for _, r := range g.handlers.regions {
		g.writeLinef("%s = func() int {", r.fn)
		g.emitRegion(r)
		g.writeLine("\treturn rt.ResumeNext // not reached")
		g.writeLine("}")
	}
	g.trapping = true
}

// emitMainFlow writes the statements of the main program. With RESUME label
// they get an entry for each label.
func (g *CodeGenerator) emitMainFlow(flow []byte) {
	if g.handlers == nil || len(g.handlers.labels) == 0 {
		g.buf.Write(flow)
		return
	}
	g.writeLine("rt.RunResumable(func(resume_ int) {")
	g.writeLine("switch resume_ {")
	for i, label := range g.handlers.labels {
		g.writeLinef("case %d: goto %s", i+1, g.labelName(label))
	}
	g.writeLine("}")
	g.buf.Write(flow)
	g.writeLine("})")
}

// inHandler reports whether the closure of a handler is being emitted.
func (g *CodeGenerator) inHandler() bool {
	return g.inGosub() && g.gosubs.current.isHandler
}

func (g *CodeGenerator) emitOnError(s *ast.OnErrorGotoStatement) {
	g.needErrState = true
	if s.Target == "0" || s.Target == "" {
		g.writeLine("errState.SetHandler(\"\", nil) // ON ERROR GOTO 0 — disable error trapping")
		return
	}
	fn := "nil"
	if r := g.handlers.byTarget[strings.ToUpper(s.Target)]; r != nil {
		fn = r.fn
	}
	g.writeLinef("errState.SetHandler(%q, %s) // ON ERROR GOTO %s", g.labelName(s.Target), fn, s.Target)
}

func (g *CodeGenerator) emitResume(s *ast.ResumeStatement) {
	comment := strings.TrimSpace("RESUME " + s.Type)
	if !g.inHandler() {
		action := map[string]string{"NEXT": "rt.ResumeNext", "": "rt.ResumeRetry"}[s.Type]
		if g.handlers == nil {
			action = ""
		} else if n := g.handlers.labelNumber(s.Type); n != 0 {
			action = fmt.Sprint(n)
		}
		if action == "" || !g.inGosub() && g.procedureKind() == "" {
			g.writeLinef("rt.Raise(20) // %s without error", comment)
		} else { // a handler may have called this subroutine or procedure
			g.writeLinef("errState.Resume(%s) // %s", action, comment)
		}
		return
	}
	g.writeLine("errState.ClearError()")
	switch s.Type {
	case "NEXT":
		g.writeLinef("return rt.ResumeNext // %s", comment)
	case "":
		g.writeLinef("return rt.ResumeRetry // %s", comment)
	default:
		g.writeLinef("return %d // %s", g.handlers.labelNumber(s.Type), comment)
	}
}

// canTrap reports whether stmt is emitted as a whole inside errState.Trap. The
// others cannot fail, or contain statements or jumps, which must stay outside
// of the Go closure.
func (g *CodeGenerator) canTrap(stmt ast.Statement) bool {
	switch s := stmt.(type) {
	case *ast.IfStatement, *ast.ForStatement, *ast.WhileStatement, *ast.DoLoopStatement, *ast.SelectCaseStatement,
		*ast.GotoStatement, *ast.GosubStatement, *ast.ExitStatement,
		*ast.OnComputedGotoStatement, *ast.OnComputedGosubStatement, *ast.OnErrorGotoStatement, *ast.OnEventGosubStatement,
		*ast.EndStatement, *ast.StopStatement, *ast.SystemStatement,
		*ast.LabelStatement, *ast.LineNumberStatement, *ast.RemStatement, *ast.DataStatement, *ast.RestoreStatement,
		*ast.OptionBaseStatement, *ast.DefTypeStatement, *ast.TypeBlockStatement,
		*ast.ClearStatement, *ast.EraseStatement,
		*ast.SubDeclaration, *ast.FunctionDeclaration, *ast.DefFnDeclaration:
		return false
	case *ast.ReturnStatement:
		return !g.inGosub() // RETURN without GOSUB
	case *ast.BeepStatement:
		return s.Count != nil
	case *ast.PrintStatement:
		return s.Format != nil || !g.cannotFail(s.Expressions...)
	case *ast.ScopeStatement:
		return len(arrayDecls(s)) > 0
	case *ast.DimStatement:
		for _, d := range s.Declarations {
			if len(d.Dimensions) > 0 {
				return true
			}
		}
		return false
	}
	return true
}

// cannotFail reports whether the expressions are so simple that they need no
// trap: comparisons of variables and literals.
func (g *CodeGenerator) cannotFail(exprs ...ast.Expression) bool {
	for _, e := range exprs {
		if e == nil || reflect.ValueOf(e).IsNil() {
			continue
		}
		switch e := e.(type) {
		case *ast.NumberLiteral, *ast.StringLiteral:
		case *ast.Identifier:
			name := e.Name + e.TypeSuffix
			if g.isFuncName(name) || isBuiltinIdent(strings.ToUpper(name)) {
				return false
			}
		case *ast.GroupExpr:
			if !g.cannotFail(e.Inner) {
				return false
			}
		case *ast.UnaryExpr:
			if e.Operator != "-" || !g.cannotFail(e.Operand) {
				return false
			}
		case *ast.BinaryExpr:
			if goComparison(e.Operator) == "" || !g.cannotFail(e.Left, e.Right) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// resumeCases returns the labels of RESUME label that a goto can reach from
// here, as further arguments of rt.Gosub or errState.Trap and as cases for the
// result.
func (g *CodeGenerator) resumeCases() (args string, cases []string) {
	if g.handlers == nil || g.procedureKind() != "" {
		return "", nil
	}
	for i, label := range g.handlers.labels {
		if !g.inGosub() || g.gosubs.current.labels[strings.ToUpper(label)] {
			args += fmt.Sprintf(", %d", i+1)
			cases = append(cases, fmt.Sprintf("case %d: goto %s", i+1, g.labelName(label)))
		}
	}
	return args, cases
}

// emitTrap emits the statements that emit writes inside errState.Trap, and the
// jumps that RESUME label or RETURN in a handler can ask for at this place.
func (g *CodeGenerator) emitTrap(emit func()) {
	outer := g.buf
	g.buf = bytes.Buffer{}
	g.trapping = false
	g.indent++
	emit()
	g.indent--
	g.trapping = true
	stmts := g.buf
	g.buf = outer

	args, cases := g.resumeCases()
	if g.handlers.returns && g.inGosub() {
		args += ", rt.ResumeReturn"
		cases = append(cases, "case rt.ResumeReturn: return // RETURN")
	}
	if len(cases) == 0 {
		g.writeLine("errState.Trap(func() {")
		g.buf.Write(stmts.Bytes())
		g.writeLine("})")
		return
	}
	g.writeLine("switch errState.Trap(func() {")
	g.buf.Write(stmts.Bytes())
	g.writeLinef("}%s) {", args)
	for _, c := range cases {
		g.writeLine(c)
	}
	g.writeLine("}")
}

// tempVar returns a new name for a Go variable.
func (g *CodeGenerator) tempVar(prefix string) string {
	g.tempCount++
	return fmt.Sprintf("%s_%d", prefix, g.tempCount-1)
}

// emitTrappedInt evaluates the Go int expression val in a trap and returns the
// variable with its value, which is 0 after RESUME NEXT.
func (g *CodeGenerator) emitTrappedInt(val string) string {
	v := g.tempVar("val")
	g.writeLinef("%s := 0", v)
	g.emitTrap(func() { g.writeLinef("%s = %s", v, val) })
	return v
}

// emitLoopStart emits the first line of a loop that runs while the Go condition
// cond, made from expr, is true.
func (g *CodeGenerator) emitLoopStart(expr ast.Expression, cond string) {
	if !g.trapping || g.cannotFail(expr) {
		g.writeLinef("for %s {", cond)
		g.indent++
		return
	}
	g.writeLine("for {")
	g.indent++
	if g.handlers.lines && g.lastLine > 0 {
		g.writeLinef("errState.Line = %d // the body has changed it", g.lastLine)
	}
	g.emitTrappedLoopTest(cond)
}

// emitTrappedLoopTest leaves the Go loop if cond is false.
func (g *CodeGenerator) emitTrappedLoopTest(cond string) {
	v := g.tempVar("loop")
	g.writeLinef("%s := false", v)
	g.emitTrap(func() { g.writeLinef("%s = %s", v, cond) })
	g.writeLinef("if !%s { break }", v)
}

// emitTrappedFor runs the assignments of a FOR header in a trap. vars are the Go
// variables to declare. It returns the name of a variable that is true if the
// loop can start.
func (g *CodeGenerator) emitTrappedFor(goType, vars string, assignments []string) string {
	ok := g.tempVar("start")
	g.writeLinef("var %s %s", vars, goType)
	g.writeLinef("%s := false", ok)
	g.emitTrap(func() {
		for _, a := range assignments {
			g.writeLine(a)
		}
		g.writeLinef("%s = true", ok)
	})
	return ok
}

// emitTrappedIf emits an IF whose conditions can fail. It returns false, and
// emits nothing, if they cannot.
func (g *CodeGenerator) emitTrappedIf(s *ast.IfStatement) bool {
	conds := []ast.Expression{s.Condition}
	for _, c := range s.ElseIfClauses {
		conds = append(conds, c.Condition)
	}
	if g.cannotFail(conds...) {
		return false
	}
	var b branches
	b.variable = g.tempVar("branch")
	head := *s
	head.ThenBlock = b.add(s.ThenBlock)
	head.ElseIfClauses = append([]ast.ElseIfClause(nil), s.ElseIfClauses...)
	for i := range head.ElseIfClauses {
		head.ElseIfClauses[i].Body = b.add(s.ElseIfClauses[i].Body)
	}
	head.ElseBlock = b.add(s.ElseBlock)
	g.emitBranches(b, &head)
	return true
}

func (g *CodeGenerator) emitTrappedSelect(s *ast.SelectCaseStatement) {
	var b branches
	b.variable = g.tempVar("branch")
	head := *s
	head.Cases = append([]ast.CaseClause(nil), s.Cases...)
	for i := range head.Cases {
		head.Cases[i].Body = b.add(s.Cases[i].Body)
	}
	head.ElseBlock = b.add(s.ElseBlock)
	g.emitBranches(b, &head)
}

// branches holds the blocks of an IF or SELECT. The trap only selects a block:
// it sets variable to the number of the block, which runs after the trap.
type branches struct {
	variable string
	blocks   [][]ast.Statement
}

// add stores a block and returns the block that selects it.
func (b *branches) add(block []ast.Statement) []ast.Statement {
	if len(block) == 0 {
		return nil
	}
	b.blocks = append(b.blocks, block)
	return []ast.Statement{&goStatement{code: fmt.Sprintf("%s = %d", b.variable, len(b.blocks))}}
}

// emitBranches emits head, which selects a block of b, and then the blocks.
func (g *CodeGenerator) emitBranches(b branches, head ast.Statement) {
	g.writeLine("{")
	g.indent++
	g.writeLinef("%s := 0", b.variable)
	g.emitTrap(func() { g.emitStatement(head) })
	g.writeLinef("switch %s {", b.variable)
	for i, block := range b.blocks {
		g.writeLinef("case %d:", i+1)
		g.indent++
		for _, stmt := range block {
			g.emitStatement(stmt)
		}
		g.indent--
	}
	g.writeLine("}")
	g.indent--
	g.writeLine("}")
}
