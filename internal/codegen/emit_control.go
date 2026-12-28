package codegen

import (
	"fmt"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// IF / THEN / ELSE — conditional control flow mapping
//
// BASIC's IF maps almost 1-to-1 onto Go's if/else if/else chain.  The
// structural difference that requires care is BASIC's numeric truth model:
// any non-zero numeric value is true (0 is false), whereas Go requires an
// explicit bool in a condition expression.
//
// The helper toBoolExprFromNode() bridges this gap.  It inspects the AST node:
// a comparison becomes a Go comparison; any other expression, including the
// logical operators (AND/OR/NOT), is a number and gets "!= 0".
//
// ELSEIF clauses are unrolled into the natural Go "} else if … {" pattern
// by iterating s.ElseIfClauses.  The recursive body walks emit nested
// statements at increased indentation, producing correctly formatted output.
//
// TUTORIAL — Type system differences between BASIC and Go
//
// BASIC uses a C-like numeric truth model: 0 is false, anything else is true.
// This means the following BASIC code is valid:
//
//   X = 5
//   IF X THEN PRINT "non-zero"    ' prints "non-zero"
//   IF X - 5 THEN PRINT "also"   ' does NOT print (X - 5 == 0)
//
// Go requires conditions to be explicitly boolean; "if 5 {}" is a compile error.
//
// When transpiling, we must bridge this semantic gap. The
// toBoolExprFromNode() helper uses a comparison as it is and wraps any other
// expression with "!= 0":
//
//   IF X > 3 → if (x > 3) {          (already boolean, no wrapping)
//   IF X     → if (x) != 0 {         (numeric, needs != 0)
//   IF X AND Y → if (int(x) & int(y)) != 0 {   (bitwise AND, numeric result)
//
// Outside a condition a comparison is a number: rt.BoolInt() gives -1 for true
// and 0 for false.
//
// TUTORIAL — Single-line vs. block IF
//
// Turbo BASIC supports two syntactic forms of IF:
//
//   Single-line:  IF X > 0 THEN PRINT X ELSE PRINT 0
//   Block form:   IF X > 0 THEN
//                     PRINT X
//                 ELSE
//                     PRINT 0
//                 END IF
//
// The parser (Phase 2) normalises both forms into the same ast.IfStatement
// node with ThenBlock and ElseBlock slices. emitIf() therefore only needs to
// handle the block form — the single-line form is already transformed.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitIf(s *ast.IfStatement) {
	if g.trapping && g.emitTrappedIf(s) {
		return
	}
	g.writeLinef("if %s {", g.toBoolExprFromNode(s.Condition))
	g.indent++
	for _, stmt := range s.ThenBlock {
		g.emitStatement(stmt)
	}
	g.indent--

	for _, clause := range s.ElseIfClauses {
		g.writeLinef("} else if %s {", g.toBoolExprFromNode(clause.Condition))
		g.indent++
		for _, stmt := range clause.Body {
			g.emitStatement(stmt)
		}
		g.indent--
	}

	if len(s.ElseBlock) > 0 {
		g.writeLine("} else {")
		g.indent++
		for _, stmt := range s.ElseBlock {
			g.emitStatement(stmt)
		}
		g.indent--
	}

	g.writeLine("}")
}

// ---------------------------------------------------------------------------
// FOR / NEXT — numeric loop control flow mapping
//
// BASIC's FOR loop is more subtle than it appears.  The STEP value may be
// positive, negative, or zero, and BASIC requires the loop body to execute
// zero times if the initial value is already past the end value in the given
// direction.  A simple Go "for i = start; i <= end; i += step" is wrong for
// negative steps.
//
// The emitted loop handles all three cases with a single compound condition:
//
//	for counter = start;
//	    (step >= 0 && counter <= end) ||
//	    (step < 0 && counter >= end);
//	    counter += step { … }
//
// To avoid re-evaluating the STEP and END expressions on every iteration
// (which would be wrong if they contained side effects), both are captured
// in temporary variables (end_N, step_N) before the loop header.  The
// tempCount field provides a monotonically increasing suffix to guarantee
// uniqueness across multiple FOR loops in the same scope.
//
// TUTORIAL — Source-language semantics vs. target-language idioms
//
// A key skill in compiler construction is understanding exactly what the
// source language guarantees and mapping those guarantees faithfully to the
// target language, even when the source construct has no direct target analog.
//
// BASIC's FOR loop guarantees:
//   1. The END and STEP expressions are evaluated exactly once before the loop
//      begins (not on every iteration).
//   2. The loop direction determines the termination condition: upward-counting
//      loops use <=, downward-counting loops use >=.
//   3. A STEP of zero counts as upward: the loop runs while counter <= end.
//
// Go's "for init; cond; post" loop evaluates the condition before each
// iteration, which matches BASIC. But Go has no built-in support for
// direction-aware stepping. The solution used here is a compound boolean
// condition that encodes all three cases simultaneously:
//
//   (step >= 0 && counter <= end) ||
//   (step < 0 && counter >= end)
//
// This is a common pattern when mapping a richer source construct to a more
// primitive target construct: encode the richer semantics as explicit logic in
// the target language rather than relying on language-level support.
//
// The tempCount field demonstrates another common technique: generating unique
// temporary variable names. Each FOR loop needs its own end_N / step_N pair,
// and a simple monotonically-increasing counter is the simplest way to
// guarantee uniqueness without a full name-allocation pass.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitFor(s *ast.ForStatement) {
	counter := mangleName(s.Counter.Name + s.Counter.TypeSuffix)
	if g.isResultVar(s.Counter) {
		counter = g.funcRetVar
		g.declared[counter] = true
	}
	target := counter
	if g.paramsByRef[counter] {
		target = "(*" + counter + ")"
	}
	end := g.orderScope([]ast.Expression{s.Start, s.End, s.Step})
	startExpr := g.value(s.Start)
	endExpr := g.value(s.End)

	stepExpr := "1"
	if s.Step != nil {
		stepExpr = g.value(s.Step)
	}
	inOrder := g.changed != nil
	end()

	// Use a helper temp for end and step so they are evaluated once.
	// Cast both to the counter's Go type to avoid mismatched-type errors: BASIC
	// is dynamically typed but Go requires homogeneous operands in comparisons.
	endVar := fmt.Sprintf("end_%d", g.tempCount)
	stepVar := fmt.Sprintf("step_%d", g.tempCount)
	g.tempCount++

	// Prefer the hoisted/declared type for the counter — it reflects
	// DIM AS declarations (e.g., DIM i AS SINGLE → float32) which override
	// the suffix-based inference from goTypeForIdent.
	counterType := g.scalarType(s.Counter.Name + s.Counter.TypeSuffix)
	if counter == g.funcRetVar {
		counterType = g.funcRetType
	} else {
		g.use(counter, counterType)
	}
	// The braces keep these declarations out of the surrounding block: Go does
	// not allow a goto over a declaration in its own block.
	g.writeLine("{")
	g.indent++
	step := s.Step
	if step == nil {
		step = &ast.NumberLiteral{Value: 1}
	}
	endExpr = g.convertTo(counterType, endExpr, s.End)
	stepExpr = g.convertTo(counterType, stepExpr, step)
	startExpr = g.convertTo(counterType, startExpr, s.Start)
	// Calls and errors in the header must come from left to right too.
	acts := func(code string, exprs ...ast.Expression) bool {
		return !g.cannotFail(exprs...) || strings.Contains(code, "rt.")
	}
	inOrder = inOrder || acts(startExpr, s.Start) && acts(endExpr+stepExpr, s.End, s.Step)
	assignments := []string{endVar + " = " + endExpr, stepVar + " = " + stepExpr, target + " = " + startExpr}
	vars := endVar + ", " + stepVar
	if inOrder {
		startVar := g.tempVar("first")
		assignments = append([]string{startVar + " = " + startExpr}, assignments...)
		assignments[3] = target + " = " + startVar
		vars += ", " + startVar
	}
	init := assignments[len(assignments)-1]
	cond := fmt.Sprintf("(%s >= 0 && %s <= %s) || (%s < 0 && %s >= %s)",
		stepVar, target, endVar,
		stepVar, target, endVar)
	// The conversion to the type of the counter can raise "Overflow".
	converts := strings.Contains(startExpr+endExpr+stepExpr, "rt.To") || strings.Contains(startExpr+endExpr+stepExpr, "rt.Overflow")
	if g.trapping && (converts || !g.cannotFail(s.Start, s.End, s.Step)) {
		start := g.emitTrappedFor(counterType, vars, assignments)
		init, cond = "", start+" && ("+cond+")"
	} else {
		for _, a := range assignments[:len(assignments)-1] {
			g.writeLine(strings.Replace(a, " = ", " := ", 1))
		}
	}
	g.writeLinef("for %s; %s; %s += %s {", init, cond, target, stepVar)
	g.indent++
	g.pushLoop("FOR")
	for _, stmt := range s.Body {
		g.emitStatement(stmt)
	}
	// The last value may be the largest one of the type: do not wrap around.
	switch counterType {
	case "int16":
		g.writeLinef("if n_ := int64(%s) + int64(%s); n_ > 32767 || n_ < -32768 { break }", target, stepVar)
	case "int32":
		g.writeLinef("if n_ := int64(%s) + int64(%s); n_ > 2147483647 || n_ < -2147483648 { break }", target, stepVar)
	default:
		if g.canOverflow(counterType, &ast.BinaryExpr{Left: s.End, Operator: "+", Right: step}) {
			g.writeLinef("if n_ := %s + %s; n_-n_ != 0 { break }", target, stepVar)
		}
	}
	g.indent--
	g.writeLine("}")
	g.popLoop()
	g.indent--
	g.writeLine("}")
}

// ---------------------------------------------------------------------------
// WHILE / WEND
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitWhile(s *ast.WhileStatement) {
	// Braces for the exit label, as in emitFor.
	g.writeLine("{")
	g.indent++
	g.emitLoopStart(s.Condition, g.toBoolExprFromNode(s.Condition))
	g.emitYield(s.Condition, s.Body)
	g.pushLoop("WHILE")
	for _, stmt := range s.Body {
		g.emitStatement(stmt)
	}
	g.indent--
	g.writeLine("}")
	g.popLoop()
	g.indent--
	g.writeLine("}")
}

// ---------------------------------------------------------------------------
// DO / LOOP
// ---------------------------------------------------------------------------

// emitYield emits a short pause for a loop that only waits, so that it does not
// use a whole core: the body is empty and the condition, which can be nil, calls
// no function of the program.
func (g *CodeGenerator) emitYield(cond ast.Expression, body []ast.Statement) {
	waits := onlyComments(body)
	walkNodes(cond, func(n any) bool {
		switch n := n.(type) {
		case *ast.FunctionCall:
			waits = waits && !g.isFuncName(n.Name)
		case *ast.ArrayAccess:
			waits = waits && !g.isFuncName(n.Name+n.TypeSuffix)
		case *ast.Identifier:
			waits = waits && !g.isFuncName(n.Name+n.TypeSuffix)
		}
		return waits
	})
	if waits {
		g.writeLine("rt.LoopYield()")
	}
}

// onlyComments reports whether body has no statement that does something.
func onlyComments(body []ast.Statement) bool {
	for _, stmt := range body {
		switch stmt.(type) {
		case *ast.RemStatement, *ast.LabelStatement, *ast.LineNumberStatement:
		default:
			return false
		}
	}
	return true
}

func (g *CodeGenerator) emitDoLoop(s *ast.DoLoopStatement) {
	// Braces for the exit label, as in emitFor.
	g.writeLine("{")
	g.indent++
	g.pushLoop("DO")
	g.emitDoLoopFor(s)
	g.popLoop()
	g.indent--
	g.writeLine("}")
}

// emitDoLoopFor emits the Go loop of a DO statement.
func (g *CodeGenerator) emitDoLoopFor(s *ast.DoLoopStatement) {
	if s.Condition == nil {
		// Infinite loop: DO ... LOOP
		g.writeLine("for {")
		g.indent++
		g.emitYield(nil, s.Body)
		for _, stmt := range s.Body {
			g.emitStatement(stmt)
		}
		g.indent--
		g.writeLine("}")
		return
	}

	boolCond := g.toBoolExprFromNode(s.Condition)

	if s.TestAtTop {
		if s.IsUntil {
			boolCond = "!(" + boolCond + ")"
		}
		g.emitLoopStart(s.Condition, boolCond)
		g.emitYield(s.Condition, s.Body)
		for _, stmt := range s.Body {
			g.emitStatement(stmt)
		}
		g.indent--
		g.writeLine("}")
	} else {
		// Test at bottom.
		g.writeLine("for {")
		g.indent++
		g.emitYield(s.Condition, s.Body)
		for _, stmt := range s.Body {
			g.emitStatement(stmt)
		}
		if g.trapping && !g.cannotFail(s.Condition) {
			if s.IsUntil {
				boolCond = "!(" + boolCond + ")"
			}
			g.emitTrappedLoopTest(boolCond)
		} else if s.IsUntil {
			g.writeLinef("if %s { break }", boolCond)
		} else {
			g.writeLinef("if !(%s) { break }", boolCond)
		}
		g.indent--
		g.writeLine("}")
	}
}

// ---------------------------------------------------------------------------
// SELECT CASE
// ---------------------------------------------------------------------------

// emitSelectTest returns the Go code of the tested expression, and a node with
// the type of that code for comparePair. A constant has no type of its
// own in Go, so it becomes a float64.
func (g *CodeGenerator) emitSelectTest(test ast.Expression) (string, ast.Expression) {
	val := g.emitExpr(test)
	constant := true
	walkNodes(test, func(n any) bool {
		switch n.(type) {
		case *ast.NumberLiteral, *ast.UnaryExpr, *ast.BinaryExpr, *ast.GroupExpr:
		default:
			constant = false
		}
		return constant
	})
	if constant {
		val = "float64(" + val + ")"
		test = &ast.NumberLiteral{NumType: ast.NumDouble}
	}
	return val, &ast.GroupExpr{Inner: test} // the group hides a literal
}

func (g *CodeGenerator) emitSelectCase(s *ast.SelectCaseStatement) {
	if g.trapping {
		g.emitTrappedSelect(s)
		return
	}
	testExpr, testNode := g.emitSelectTest(s.TestExpr)
	testType := g.goTypeForExpr(s.TestExpr)
	single := onlyLiterals(s.TestExpr) && (testType == "float32" || testType == "float64") && !g.isDouble(s.TestExpr)
	testVar := fmt.Sprintf("sel_%d", g.tempCount)
	g.tempCount++
	// Braces for the same reason as in emitFor.
	g.writeLine("{")
	g.indent++
	g.writeLinef("%s := %s", testVar, testExpr)
	if len(s.Cases) == 0 {
		g.writeLinef("_ = %s", testVar) // no CASE reads it
	}

	// Emit as a Go "switch {}" (tagless switch on boolean conditions) rather
	// than an if/else chain.  EXIT inside a CASE body leaves the loop around
	// the switch with a goto; see emitExit.
	hasSwitch := len(s.Cases) > 0 || len(s.ElseBlock) > 0
	if hasSwitch {
		g.writeLine("switch {")
	}
	// compare returns (test op value), with both sides cast to the wider type.
	compare := func(op string, value ast.Expression) string {
		if goOp := goComparison(op); goOp != "" {
			op = goOp // = and <> of CASE IS
		}
		code := g.emitExpr(value)
		l, r := g.comparePair(testNode, value, testVar, code)
		if single && !g.isDouble(value) { // CASE X after SELECT CASE .1 compares as IF .1 = X
			l, r = "float32("+testVar+")", toSingle(value, code)
		}
		return fmt.Sprintf("%s %s %s", l, op, r)
	}
	for _, c := range s.Cases {
		condParts := make([]string, 0, len(c.Values))
		for _, cv := range c.Values {
			if cv.IsRange {
				condParts = append(condParts, fmt.Sprintf("(%s && %s)", compare(">=", cv.Value), compare("<=", cv.EndValue)))
			} else if cv.IsComparison {
				condParts = append(condParts, "("+compare(cv.Comparison, cv.Value)+")")
			} else {
				condParts = append(condParts, "("+compare("==", cv.Value)+")")
			}
		}
		cond := strings.Join(condParts, " || ")
		g.writeLinef("case %s:", cond)
		g.indent++
		for _, stmt := range c.Body {
			g.emitStatement(stmt)
		}
		g.indent--
	}

	if len(s.ElseBlock) > 0 {
		g.writeLine("default:")
		g.indent++
		for _, stmt := range s.ElseBlock {
			g.emitStatement(stmt)
		}
		g.indent--
	}

	if hasSwitch {
		g.writeLine("}")
	}
	g.indent--
	g.writeLine("}")
}

// ---------------------------------------------------------------------------
// GOTO / GOSUB / RETURN
//
// TUTORIAL — GOTO: a case of near-direct mapping
//
// GOTO is one of the simplest BASIC constructs to transpile because Go also
// has a goto statement. The mapping is almost 1-to-1:
//
//   BASIC:  GOTO 100           Go: goto line_100
//   BASIC:  GOTO ErrorHandler  Go: goto label_ErrorHandler
//
// The only work required is translating the BASIC label reference (which may
// be a bare line number like "100" or a symbolic name like "ErrorHandler")
// into a legal Go identifier. This is the job of labelName().
//
// However, Go's goto has an important restriction: it cannot jump forward
// over a variable declaration in the same scope. For example, this is a
// Go compile error:
//
//   goto skip
//   x := 5    // ← goto jumps over this declaration
//   skip:
//
// BASIC programs frequently do this because their variables are implicitly
// declared anywhere. The solution used here is variable hoisting: when any
// GOTO exists in the program, all main-level variables are declared with "var"
// at the top of basicMain() (see collectMainVariables in codegen.go), before any
// goto target label, making the jump-over problem impossible.
//
// TUTORIAL — GOSUB: a case of semantic mismatch
//
// GOSUB is harder because Go has no "goto and come back". Each GOSUB target
// is therefore turned into a closure; see emit_gosub.go.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitGoto(s *ast.GotoStatement) {
	label := g.labelName(s.Target)
	g.writeLinef("goto %s", label)
}

// ---------------------------------------------------------------------------
// EXIT
// ---------------------------------------------------------------------------

// loopCtx is one loop around the statement being emitted.
type loopCtx struct {
	kind  string // FOR, WHILE or DO
	label string // Go label after the loop; "" until an EXIT needs it
}

func (g *CodeGenerator) pushLoop(kind string) {
	g.loops = append(g.loops, loopCtx{kind: kind})
}

// popLoop ends the innermost loop. It must be called right after the closing
// brace of the Go loop, because it writes the label that EXIT jumps to.
func (g *CodeGenerator) popLoop() {
	last := len(g.loops) - 1
	if label := g.loops[last].label; label != "" { // Go rejects unused labels
		g.writeLinef("%s:", label)
	}
	g.loops = g.loops[:last]
}

// emitWithExit emits an IF or SELECT block. kind is its EXIT type. Only a block
// that contains such an EXIT gets a label, in braces as in emitFor. EXIT IF in
// a single-line IF leaves the block around it.
func (g *CodeGenerator) emitWithExit(kind string, s ast.Statement, emit func()) {
	ifStmt, ok := s.(*ast.IfStatement)
	if ok && ifStmt.IsSingleLine || !containsExit(s, kind) {
		emit()
		return
	}
	g.writeLine("{")
	g.indent++
	g.pushLoop(kind)
	emit()
	g.popLoop()
	g.indent--
	g.writeLine("}")
}

// containsExit reports whether stmt contains EXIT kind.
func containsExit(stmt ast.Statement, kind string) bool {
	found := false
	walkStatement(stmt, func(s ast.Statement) {
		e, ok := s.(*ast.ExitStatement)
		found = found || ok && strings.EqualFold(e.ExitType, kind)
	})
	return found
}

func (g *CodeGenerator) emitExit(s *ast.ExitStatement) {
	exitType := strings.ToUpper(s.ExitType)
	switch exitType {
	case "FOR", "DO", "WHILE", "LOOP", "SELECT", "IF":
		// A Go break would leave the innermost loop or switch of any kind.
		for i := len(g.loops) - 1; i >= 0; i-- {
			loop := &g.loops[i]
			// EXIT LOOP leaves the innermost DO or WHILE, as in the VM.
			if loop.kind != exitType && (exitType != "LOOP" || loop.kind != "DO" && loop.kind != "WHILE") {
				continue
			}
			if loop.label == "" {
				loop.label = fmt.Sprintf("exit_%d", g.tempCount)
				g.tempCount++
			}
			g.writeLinef("goto %s", loop.label)
			return
		}
		g.writeLine("break")
	case "SUB", "FUNCTION":
		if g.inGosub() {
			// Leaves only the closure; emitGosubExitCheck does the rest.
			g.writeLine("gosubExit = true")
			g.writeLine("return")
			return
		}
		if g.funcRetVar != "" {
			g.writeLinef("return %s", g.funcRetVar)
			return
		}
		g.writeLine("return")
	case "DEF":
		if g.inGosub() {
			g.writeLine("gosubExit = true")
			g.writeLine("return")
			return
		}
		// EXIT DEF exits a DEF FN multi-line function (equivalent to return)
		if g.inDefFn {
			g.writeLinef("return %s", g.funcRetVar)
		} else {
			g.writeLine("return")
		}
	default:
		g.writeLinef("// EXIT %s (unsupported)", s.ExitType)
	}
}
