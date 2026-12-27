package codegen

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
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
	target    string          // label as written in the source
	fn        string          // name of the Go closure
	stmts     []ast.Statement // reachable top-level statements, in source order
	labels    map[string]bool // upper-cased labels defined in stmts
	runsOff   bool            // the flow can pass the last statement of the body
	isHandler bool            // an ON ERROR GOTO handler; see emit_onerror.go
}

// gosubScope holds the GOSUB state of the Go function being generated.
type gosubScope struct {
	regions  []*gosubRegion
	byTarget map[string]*gosubRegion // by upper-cased label
	current  *gosubRegion            // closure being emitted; nil in the normal flow
	exitType string                  // "SUB", "FUNCTION" or "DEF" when a closure can end the procedure
	consts   map[string]bool         // mangled CONST names declared at the top of the procedure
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
	case *ast.ReturnStatement, *ast.GotoStatement, *ast.EndStatement, *ast.StopStatement, *ast.SystemStatement,
		*ast.ResumeStatement:
		return true
	case *ast.ExitStatement:
		t := strings.ToUpper(s.ExitType)
		return t == "SUB" || t == "FUNCTION" || t == "DEF"
	case *ast.IfStatement, *ast.SelectCaseStatement:
		if containsExit(stmt, "IF") || containsExit(stmt, "SELECT") {
			return false
		}
		// Without ELSE the last block is empty, so the flow can pass.
		for _, block := range childBlocks(stmt) {
			if !blockEndsFlow(block) {
				return false
			}
		}
		return true
	case *ast.DoLoopStatement:
		if s.Condition != nil {
			return false
		}
		endless := true
		walkStatement(stmt, func(s ast.Statement) {
			if _, ok := s.(*ast.ExitStatement); ok && !endsFlow(s) {
				endless = false
			}
		})
		return endless
	}
	return false
}

// blockEndsFlow reports whether control never passes the end of block.
func blockEndsFlow(block []ast.Statement) bool {
	return len(block) > 0 && endsFlow(block[len(block)-1])
}

// fail records the first error of the generation; Generate returns it.
func (g *CodeGenerator) fail(pos ast.Position, format string, args ...any) {
	if g.err == nil {
		g.err = &Error{pos, fmt.Sprintf(format, args...)}
	}
}

// Error is an error in the BASIC program that only the generator can see.
type Error struct {
	Pos ast.Position
	Msg string
}

func (e *Error) Error() string { return fmt.Sprintf("line %d: %s", e.Pos.Line, e.Msg) }

// labelPositions maps each label to the index of the top-level statement that is
// or contains it.
func labelPositions(body []ast.Statement) map[string]int {
	labelAt := make(map[string]int)
	for i, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			if key := labelKey(s); key != "" {
				labelAt[key] = i
			}
		})
	}
	return labelAt
}

// closureName returns the name of the Go closure for a label. Label names
// cannot start with a digit, so names and line numbers stay distinct.
func (g *CodeGenerator) closureName(prefix, target string) string {
	name := g.labelName(target)
	if n, isLabel := strings.CutPrefix(name, "label_"); isLabel {
		return prefix + n
	}
	return prefix + strings.TrimPrefix(name, "line_")
}

// newGosubScope finds the GOSUB targets of one function body and their regions.
func (g *CodeGenerator) newGosubScope(body []ast.Statement) *gosubScope {
	scope := &gosubScope{byTarget: make(map[string]*gosubRegion)}

	labelAt := labelPositions(body)
	// RESUME label keeps the active GOSUBs, so a RETURN can follow it.
	var resumed []int
	if g.handlers != nil && g.procedureKind() == "" {
		for _, label := range g.handlers.labels {
			if start, ok := labelAt[strings.ToUpper(label)]; ok && reachesReturn(body, labelAt, start) {
				resumed = append(resumed, start)
			}
		}
	}
	addTarget := func(pos ast.Position, target string) {
		key := strings.ToUpper(target)
		if scope.byTarget[key] != nil {
			return
		}
		start, ok := labelAt[key]
		if !ok || labelKey(body[start]) != key {
			g.fail(pos, "GOSUB %s: no such label at the top level of this program part", target)
			return
		}
		r := &gosubRegion{target: target, fn: g.closureName("gosub_", target), labels: make(map[string]bool)}
		g.fillRegion(r, body, labelAt, append([]int{start}, resumed...)...)
		scope.byTarget[key] = r
		scope.regions = append(scope.regions, r)
	}
	for _, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			switch s := s.(type) {
			case *ast.GosubStatement:
				addTarget(s.BasePos, s.Target)
			case *ast.OnComputedGosubStatement:
				for _, t := range s.Targets {
					addTarget(s.BasePos, t)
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
					if t := strings.ToUpper(e.ExitType); t == "SUB" || t == "FUNCTION" || t == "DEF" {
						scope.exitType = t
					}
				}
			})
		}
		if r.runsOff && scope.exitType == "" {
			scope.exitType = g.procedureKind()
		}
	}
	return scope
}

// procedureKind returns the EXIT type of the procedure that is being emitted,
// or "" in the main program.
func (g *CodeGenerator) procedureKind() string {
	switch {
	case g.inDefFn:
		return "DEF"
	case g.funcRetVar != "":
		return "FUNCTION"
	case g.inSubOrFunc:
		return "SUB"
	}
	return ""
}

// reachesReturn reports whether the flow from body[start] can come to a RETURN.
func reachesReturn(body []ast.Statement, labelAt map[string]int, start int) bool {
	reached, _ := reachable(body, labelAt, start)
	found := false
	for i, stmt := range body {
		if reached[i] {
			walkStatement(stmt, func(s ast.Statement) {
				if _, ok := s.(*ast.ReturnStatement); ok {
					found = true
				}
			})
		}
	}
	return found
}

// fillRegion sets r.stmts to the top-level statements that can run after a GOSUB to
// body[starts[0]], and after RESUME to the other starts; see reachable. Regions can
// share statements. r.runsOff is set if the flow can pass the end of body.
func (g *CodeGenerator) fillRegion(r *gosubRegion, body []ast.Statement, labelAt map[string]int, starts ...int) {
	var reached []bool
	reached, r.runsOff = reachable(body, labelAt, starts...)
	for i, stmt := range body {
		if reached[i] {
			r.stmts = append(r.stmts, stmt)
		}
	}
	if labelKey(r.stmts[0]) != strings.ToUpper(r.target) {
		g.referencedLabels[strings.ToUpper(r.target)] = true // the closure starts with a goto
	}
}

// reachable finds the top-level statements that can run after a jump to starts: it follows the flow to the first top-level RETURN and
// every GOTO on the way, also to a label before start. RESUME ends the flow: it
// leaves the closure of a handler, and is an error elsewhere. runsOff is set if the
// flow can pass the end of body.
func reachable(body []ast.Statement, labelAt map[string]int, starts ...int) (reached []bool, runsOff bool) {
	reached = make([]bool, len(body))
	todo := slices.Clone(starts)
	jump := func(target string) {
		// An undefined label is reported by the semantic phase.
		if i, ok := labelAt[strings.ToUpper(target)]; ok {
			todo = append(todo, i)
		}
	}
	for len(todo) > 0 {
		i := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for ; ; i++ {
			if i == len(body) {
				runsOff = true
				break
			}
			if reached[i] {
				break
			}
			reached[i] = true
			walkStatement(body[i], func(s ast.Statement) {
				switch s := s.(type) {
				case *ast.GotoStatement:
					jump(s.Target)
				case *ast.OnComputedGotoStatement:
					for _, t := range s.Targets {
						jump(t)
					}
				}
			})
			if endsFlow(body[i]) {
				break
			}
		}
	}
	return reached, runsOff
}

// blockRef is one statement block of a FOR, IF, DO, WHILE or SELECT; nil is
// the top level of a body.
type blockRef struct {
	name   string // with article, for the error message
	parent *blockRef
}

// checkJumps reports jumps into a block. Go has no such goto. A jump inside
// one block, or out of a block, is valid.
func (g *CodeGenerator) checkJumps(body []ast.Statement) {
	type jump struct {
		pos          ast.Position
		kind, target string
		from         *blockRef
	}
	var jumps []jump
	labels := make(map[string]*blockRef)

	var walk func(stmts []ast.Statement, in *blockRef)
	walk = func(stmts []ast.Statement, in *blockRef) {
		for _, stmt := range stmts {
			if key := labelKey(stmt); key != "" {
				labels[key] = in
			}
			name := ""
			switch s := stmt.(type) {
			case *ast.GotoStatement:
				jumps = append(jumps, jump{s.BasePos, "GOTO", s.Target, in})
			case *ast.OnComputedGotoStatement:
				for _, t := range s.Targets {
					jumps = append(jumps, jump{s.BasePos, "GOTO", t, in})
				}
			case *ast.OnErrorGotoStatement:
				jumps = append(jumps, jump{s.BasePos, "ON ERROR GOTO", s.Target, in})
			case *ast.ResumeStatement:
				jumps = append(jumps, jump{s.BasePos, "RESUME", s.Type, in})
			case *ast.IfStatement:
				name = "an IF"
			case *ast.ForStatement:
				name = "a FOR"
			case *ast.WhileStatement:
				name = "a WHILE"
			case *ast.DoLoopStatement:
				name = "a DO"
			case *ast.SelectCaseStatement:
				name = "a SELECT"
			}
			for _, block := range childBlocks(stmt) {
				walk(block, &blockRef{name, in})
			}
		}
	}
	walk(body, nil)

	for _, j := range jumps {
		around := map[*blockRef]bool{nil: true} // the blocks that contain the jump
		for b := j.from; b != nil; b = b.parent {
			around[b] = true
		}
		entered := "" // the outermost block that the jump enters
		for b := labels[strings.ToUpper(j.target)]; !around[b]; b = b.parent {
			entered = b.name
		}
		if entered != "" {
			g.fail(j.pos, "%s %s jumps into %s block: not supported", j.kind, j.target, entered)
		}
	}
}

// reserveConsts keeps the constants of a procedure out of the hoisted
// variables; emitConsts declares them.
func (g *CodeGenerator) reserveConsts(body []ast.Statement) {
	for _, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			if c, ok := s.(*ast.ConstStatement); ok {
				g.hoistedSet[mangleName(c.Name)] = true
			}
		})
	}
}

// emitConsts declares the constants of a procedure at its top, where the GOSUB
// closures can see them and no goto jumps over them.
func (g *CodeGenerator) emitConsts(body []ast.Statement) {
	g.gosubs.consts = make(map[string]bool)
	g.eachConst(body, func(name, goT, val string) {
		g.gosubs.consts[name] = true
		g.declared[name] = true
		g.hoistedTypes[name] = goT
		g.writeLinef("var %s = %s // CONST", name, val)
		g.writeLinef("_ = %s", name)
	})
}

// eachConst calls emit for the constants of body, with the Go name, type and value.
func (g *CodeGenerator) eachConst(body []ast.Statement, emit func(name, goT, val string)) {
	seen := make(map[string]bool)
	for _, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			c, ok := s.(*ast.ConstStatement)
			if !ok || seen[mangleName(c.Name)] {
				return
			}
			name, val := mangleName(c.Name), g.emitExpr(c.Value)
			seen[name] = true
			goT := g.constType(c)
			emit(name, goT, g.convertTo(goT, val, c.Value))
		})
	}
}

// mainConsts returns the code that runs before the first statement of the main
// program: a procedure can use its constants before the flow passes the CONST.
func (g *CodeGenerator) mainConsts() string {
	saved, savedIndent := g.buf, g.indent
	defer func() { g.buf, g.indent = saved, savedIndent }()
	g.buf, g.indent = bytes.Buffer{}, 1
	g.eachConst(g.program.Statements, func(name, _, val string) {
		g.writeLinef("%s = %s // CONST", name, val)
	})
	for i, length := range g.lengths {
		g.writeLinef("%s = %s", lengthName(i), g.intExpr(length))
	}
	return g.buf.String()
}

// emitBody emits the statements of one Go function, preceded by the closures
// for its GOSUB targets. Procedure declarations go to funcBuf.
func (g *CodeGenerator) emitBody(body []ast.Statement) {
	outer, outerLoops := g.gosubs, g.loops
	g.gosubs, g.loops = g.newGosubScope(body), nil // no goto out of a Go function
	defer func() { g.gosubs, g.loops = outer, outerLoops }()
	g.checkJumps(body)
	if g.procedureKind() != "" {
		outerLine := g.lastLine
		defer func() { g.lastLine = outerLine }()
		g.emitKeepLine(body)
		g.emitConsts(body)
	}

	isMain := g.procedureKind() == ""
	before := g.buf
	g.buf = bytes.Buffer{}
	for _, stmt := range body {
		switch stmt.(type) {
		case *ast.SubDeclaration, *ast.FunctionDeclaration, *ast.DefFnDeclaration:
			g.emitTopLevelDecl(stmt)
			continue
		}
		g.emitStatement(stmt)
	}
	flow := g.buf
	g.buf = before

	g.emitGosubClosures()
	if isMain {
		g.emitHandlers()
		g.emitMainFlow(flow.Bytes())
		return
	}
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
		g.writeLinef("var gosubExit bool // set when a subroutine ends the %s", g.gosubs.exitType)
	}
	for _, r := range regions {
		g.writeLinef("%s = func() {", r.fn)
		g.emitRegion(r)
		g.writeLine("}")
	}
	for _, name := range names {
		g.writeLinef("_ = %s", name)
	}
}

// emitRegion emits the statements of the closure of r.
func (g *CodeGenerator) emitRegion(r *gosubRegion) {
	g.gosubs.current = r
	g.indent++
	if !r.isHandler {
		g.emitKeepLine(r.stmts)
	}
	if labelKey(r.stmts[0]) != strings.ToUpper(r.target) {
		g.writeLinef("goto %s", g.labelName(r.target))
	}
	for _, stmt := range r.stmts {
		if _, isType := stmt.(*ast.TypeBlockStatement); isType {
			continue // package level; already emitted by the normal flow
		}
		g.emitStatement(stmt)
	}
	if r.runsOff {
		// The end of the program or of the procedure, not a RETURN.
		if kind := g.procedureKind(); kind != "" {
			g.emitExit(&ast.ExitStatement{ExitType: kind})
		} else {
			g.emitStatement(&ast.EndStatement{})
		}
	}
	g.indent--
	g.gosubs.current = nil
}

// inGosub reports whether a GOSUB closure is being emitted.
func (g *CodeGenerator) inGosub() bool {
	return g.gosubs != nil && g.gosubs.current != nil
}

// emitGosubCall emits the Go call for a GOSUB target. Inside a subroutine that
// contains a label of RESUME label, the jump can end here; see emit_onerror.go.
// In the normal flow rt.RunResumable catches it.
func (g *CodeGenerator) emitGosubCall(target string) {
	r := g.gosubs.byTarget[strings.ToUpper(target)]
	if r == nil {
		g.writeLine("// GOSUB " + target + ": unknown label") // Generate returns an error
		return
	}
	args, cases := "", []string(nil)
	if g.inGosub() {
		args, cases = g.resumeCases()
	}
	if len(cases) == 0 {
		g.writeLine(r.fn + "()")
		return
	}
	g.writeLinef("switch rt.Gosub(%s%s) {", r.fn, args)
	for _, c := range cases {
		g.writeLine(c)
	}
	g.writeLine("}")
}

// emitGosubExitCheck passes the end of the procedure inside a subroutine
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
	g.emitGosubCall(s.Target)
	g.emitGosubExitCheck()
}

// emitOnComputedGosub emits ON expr GOSUB t1, t2, ... as a switch with one
// call per target. A value without a target does nothing.
func (g *CodeGenerator) emitOnComputedGosub(s *ast.OnComputedGosubStatement) {
	idx := "rt.OnIndex(" + g.bitOperand(s.Expr, g.emitExpr(s.Expr)) + ")"
	if g.trapping {
		g.writeLine("{")
		defer g.writeLine("}")
		idx = g.emitTrappedInt(idx)
	}
	g.writeLinef("switch _on_idx := %s; _on_idx {", idx)
	for i, t := range s.Targets {
		g.writeLinef("case %d:", i+1)
		g.indent++
		g.emitGosubCall(t)
		g.indent--
	}
	g.writeLine("}")
	g.emitGosubExitCheck()
}

func (g *CodeGenerator) emitReturn(_ *ast.ReturnStatement) {
	if g.inHandler() {
		g.writeLine("return rt.ResumeReturn // RETURN")
		return
	}
	if g.inGosub() {
		g.writeLine("return // RETURN")
		return
	}
	g.emitRaise("3") // RETURN without GOSUB
}
