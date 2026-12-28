package codegen

import (
	"fmt"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Statement emitter – visitor pattern for statement nodes
//
// emitStatement() is the central dispatch point for the statement half of the
// visitor.  It implements the Visitor pattern without a separate Visitor
// interface: instead of calling stmt.Accept(visitor), we perform a Go
// type-switch directly on the AST node.  The result is the same — each node
// type is handled by a dedicated method — but with less boilerplate.
//
// Every branch of the switch corresponds to one BASIC statement kind.  If a
// statement kind has non-trivial output it delegates to a dedicated emit*()
// method; trivial cases (END, BEEP, …) are inlined in the switch.
//
// Statements that have no meaningful Go equivalent (POKE, ON KEY GOSUB) emit a
// comment or a no-op so the generated file still compiles.  Statements that
// are not supported never get here: the parser reports them.  The "default" branch at the bottom is a safety net that emits a
// TODO comment for any node type that was added to the parser but not yet
// handled here.
//
// TUTORIAL — The dispatch pattern
//
// In classical object-oriented compiler design, code generation uses the
// Visitor design pattern: each AST node type has an Accept(visitor) method,
// and the visitor implements a separate visit() method for every node type.
// This keeps the AST nodes and the code generator decoupled.
//
// Go's type-switch offers a simpler alternative that achieves the same
// dispatch without any interface plumbing. The pattern is:
//
//   switch s := stmt.(type) {
//   case *ast.PrintStatement:  g.emitPrint(s)
//   case *ast.ForStatement:    g.emitFor(s)
//   ...
//   }
//
// Each case gives us a typed pointer to the concrete node — no reflection or
// unsafe casts needed. Go does not check that all node types have a case; the
// default branch catches the others. This is idiomatic Go and entirely equivalent to the
// classic visitor for a single-traversal code generator.
//
// When adding support for a new BASIC statement:
//  1. Add an AST node type in internal/ast (Phase 2 output).
//  2. Add a case in this switch pointing to a new emitXxx() method.
//  3. Implement emitXxx() to write the Go equivalent to g.buf.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitStatement(stmt ast.Statement) {
	if stmt == nil {
		return
	}
	if g.trapping && g.canTrap(stmt) {
		g.emitTrap(func() { g.emitStatement(stmt) })
		return
	}
	g.markStored(stmt)
	if !isBlock(stmt) {
		defer g.orderScope(stmt)()
	}
	switch s := stmt.(type) {
	case *goStatement:
		g.writeLine(s.code)
	case *ast.PrintStatement:
		g.emitPrint(s)
	case *ast.LetStatement:
		g.emitLet(s)
	case *ast.RandomizeStatement:
		g.emitRandomize(s)
	case *ast.ArrayAssignment:
		g.emitArrayAssignment(s)
	case *ast.IfStatement:
		g.emitWithExit("IF", s, func() { g.emitIf(s) })
	case *ast.ForStatement:
		g.emitFor(s)
	case *ast.WhileStatement:
		g.emitWhile(s)
	case *ast.DoLoopStatement:
		g.emitDoLoop(s)
	case *ast.SelectCaseStatement:
		g.emitWithExit("SELECT", s, func() { g.emitSelectCase(s) })
	case *ast.GotoStatement:
		g.emitGoto(s)
	case *ast.GosubStatement:
		g.emitGosub(s)
	case *ast.ReturnStatement:
		g.emitReturn(s)
	case *ast.DimStatement:
		g.emitDim(s)
	case *ast.RedimStatement:
		g.emitRedim(s)
	case *ast.DataStatement:
		// Already collected in pre-pass; emit a comment.
		g.writeLine("// DATA (values collected into dataPool)")
	case *ast.ReadStatement:
		g.emitRead(s)
	case *ast.RestoreStatement:
		g.emitRestore(s)
	case *ast.EndStatement:
		g.emitEnd(true, "os.Exit(0)")
	case *ast.StopStatement:
		g.emitEnd(true, "os.Exit(0) // STOP")
	case *ast.SystemStatement:
		g.emitEnd(false, "os.Exit(0) // SYSTEM")
	case *ast.LineNumberStatement:
		g.emitLineNumber(s)
	case *ast.LabelStatement:
		g.emitLabel(s)
	case *ast.RemStatement:
		g.emitRem(s)
	case *ast.ExitStatement:
		g.emitExit(s)
	case *ast.SwapStatement:
		g.emitSwap(s)
	case *ast.MidAssignStatement:
		g.emitMidAssign(s)
	case *ast.DelayStatement:
		g.emitDelay(s)
	case *ast.IncrStatement:
		g.emitIncr(s)
	case *ast.DecrStatement:
		g.emitDecr(s)
	case *ast.OptionBaseStatement:
		g.writeLinef("// OPTION BASE %d", s.Value)
	case *ast.DefTypeStatement:
		g.writeLinef("// %s (handled at compile time)", s.Type)
	case *ast.ScopeStatement:
		g.writeLinef("// %s %s", s.Modifier, strings.Join(s.Variables, ", "))
		g.emitDim(&ast.DimStatement{BasePos: s.BasePos, Declarations: arrayDecls(s)})
		g.fixScope(s)
	case *ast.EraseStatement:
		g.emitErase(s)
	case *ast.BeepStatement:
		if s.Count != nil {
			g.writeLinef("for range %s { rt.Beep() } // BEEP n", g.notNegative(s.Count))
		} else {
			g.writeLine("rt.Beep() // BEEP")
		}
	case *ast.OpenStatement:
		g.emitOpen(s)
	case *ast.CloseStatement:
		g.emitClose(s)
	case *ast.FilePrintStatement:
		g.emitFilePrint(s)
	case *ast.FileInputStatement:
		g.emitFileInput(s)
	case *ast.FileWriteStatement:
		g.emitFileWrite(s)
	case *ast.FieldStatement:
		g.emitField(s)
	case *ast.LsetStatement:
		if !g.emitLsetRecord(s) {
			g.emitLset(s)
		}
	case *ast.RsetStatement:
		g.emitRset(s)
	case *ast.PutStatement:
		g.emitPut(s)
	case *ast.GetStatement:
		g.emitGet(s)
	case *ast.SeekStatement:
		g.emitSeek(s)
	case *ast.KillStatement:
		g.needFileManager = true
		g.emitChecked(fmt.Sprintf("fm.Kill(%s)", g.emitExpr(s.Filename)))
	case *ast.ShellStatement:
		g.emitChecked(fmt.Sprintf("rt.ShellStatement(%s)", g.emitExpr(s.Command)))
	case *ast.NameStatement:
		g.needFileManager = true
		g.emitChecked(fmt.Sprintf("fm.RenameFile(%s, %s)", g.value(s.OldName), g.value(s.NewName)))
	case *ast.ChdirStatement:
		g.emitChecked(fmt.Sprintf("rt.Chdir(%s)", g.emitExpr(s.Path)))
	case *ast.MkdirStatement:
		g.emitChecked(fmt.Sprintf("rt.Mkdir(%s)", g.emitExpr(s.Path)))
	case *ast.RmdirStatement:
		g.emitChecked(fmt.Sprintf("rt.Rmdir(%s)", g.emitExpr(s.Path)))
	case *ast.LocateStatement:
		g.emitLocate(s)
	case *ast.ClsStatement:
		if s.Mode != nil {
			g.writeLinef("rt.Cls(%s)", g.notNegative(s.Mode))
		} else {
			g.writeLine("rt.Cls(-1)") // not CLS 0: a graphics viewport limits it
		}
	case *ast.ScreenStatement:
		if s.Mode != nil { // SCREEN without a mode keeps the current one
			g.writeLinef("rt.ScreenMode(%s)", g.intExpr(s.Mode))
		}
	case *ast.PaletteStatement:
		g.emitPalette(s)
	case *ast.ColorStatement:
		g.emitColor(s)
	case *ast.CircleStmt:
		g.emitCircle(s)
	case *ast.LineStmt:
		g.emitLine(s)
	case *ast.PsetStatement:
		g.emitPset(s)
	case *ast.PaintStmt:
		g.emitPaint(s)
	case *ast.DrawStmt:
		g.writeLinef("rt.Draw(%s)", g.emitExpr(s.CommandString))
	case *ast.GraphicsGetStatement:
		g.emitGraphicsGet(s)
	case *ast.GraphicsPutStatement:
		g.emitGraphicsPut(s)
	case *ast.ViewStatement:
		g.emitView(s)
	case *ast.WindowStatement:
		g.emitWindow(s)
	case *ast.OnErrorGotoStatement:
		g.emitOnError(s)
	case *ast.OnComputedGotoStatement:
		g.emitOnComputedGoto(s)
	case *ast.OnComputedGosubStatement:
		g.emitOnComputedGosub(s)
	case *ast.PokeStatement:
		g.writeLinef("_ = %s; _ = %s // POKE (no-op in transpiled code)", g.value(s.Address), g.value(s.Value))
	case *ast.ConstStatement:
		g.writeLinef("// CONST %s (declared at the top)", s.Name)
	case *ast.ClearStatement:
		// CLEAR resets all variables, also those that the generator has not
		// seen yet: bodyCode replaces the mark.
		g.buf.WriteString(clearMark)
		g.fixAfterClear()
	case *ast.TypeBlockStatement:
		g.emitTypeBlock(s)
	case *ast.FnAssignStatement:
		g.writeLinef("%s = %s", g.funcRetVar, g.convertTo(g.funcRetType, g.emitExpr(s.Value), s.Value))
	case *ast.FieldAssignStatement:
		// Struct/TYPE field assignment: obj.Field = value
		field := &ast.FieldAccessExpression{BasePos: s.BasePos, Object: s.Object, Field: s.Field}
		target, val, goT := g.emitExpr(field), g.value(s.Value), g.goTypeForExpr(field)
		if !g.isRecordCopy(s.BasePos, goT, s.Value) {
			val = g.convertTo(goT, val, s.Value)
		}
		g.writeLinef("%s = %s", target, g.fixValue(field, val))
	case *ast.ResumeStatement:
		g.emitResume(s)
	case *ast.PlayStatement:
		g.writeLinef("rt.Play(%s)", g.emitExpr(s.CommandString))
	case *ast.SoundStatement:
		g.writeLinef("rt.Sound(float64(%s), float64(%s))", g.value(s.Frequency), g.value(s.Duration))
	case *ast.ErrorStatement:
		g.emitRaise(g.intExpr(s.Code))

	case *ast.OnEventGosubStatement:
		g.writeLinef("// ON %s GOSUB %s (event-driven callbacks not yet supported)", s.EventType, s.Target)

	// Sub/Function/DefFn declarations are handled separately via emitTopLevelDecl.
	case *ast.SubDeclaration:
		// Should not reach here in normal flow.
	case *ast.FunctionDeclaration:
		// Should not reach here in normal flow.
	case *ast.DefFnDeclaration:
		// Should not reach here in normal flow.

	default:
		// Catch-all: emit a TODO comment so the output still compiles.
		g.writeLinef("// TODO: %s", stmt.TokenLiteral())
	}
}

// ---------------------------------------------------------------------------
// PRINT — one call of rt.Out, which knows the column, for each item and separator
//
//	PRINT A; B      → rt.Out.Item(A), rt.Out.Item(B), rt.Out.Newline()
//	PRINT A, B      → rt.Out.Comma() between the items: the next print zone
//	PRINT TAB(n)    → rt.Out.Tab(n)
//	PRINT USING f$; → rt.Out.Using(f, values)
//	PRINT A;        → no rt.Out.Newline()
//
// rt.Out.Hold, HoldItem and Show around these calls make the statement write its
// text at once; see holdPrint.
//
// PRINT # makes the same calls on the Printer of the file.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitPrint(s *ast.PrintStatement) {
	if s.IsWrite {
		args := make([]string, 0, len(s.Expressions))
		for _, expr := range s.Expressions {
			args = append(args, g.emitPrintable(expr))
		}
		g.writeLinef("rt.Out.Write(%s)", strings.Join(args, ", "))
		return
	}
	g.emitPrintItems("rt.Out", s.Format, s.Expressions, s.Separators, s.HasTrailingSep)
}

// emitPrintItems emits the calls of PRINT and PRINT # on the Printer out.
func (g *CodeGenerator) emitPrintItems(out string, format ast.Expression, items []ast.Expression, seps []string, trailingSep bool) {
	if format != nil {
		args := make([]string, 0, len(items))
		for _, expr := range items {
			args = append(args, g.emitPrintable(expr))
		}
		using := "Using"
		if !trailingSep && out == screenPrinter {
			using = "HoldUsing"
		}
		g.writeLinef("%s.%s(%s, []interface{}{%s})", out, using, g.value(format), strings.Join(args, ", "))
		if !trailingSep {
			g.writeLinef("%s.Newline()", out)
		}
		return
	}
	var calls []printCall
	for i, expr := range items {
		if code := g.emitPrintItem(expr); code != "" {
			calls = append(calls, printCall{code, g.isQuiet(expr)})
		}
		if i < len(seps) && seps[i] == "," {
			calls = append(calls, printCall{"Comma()", true})
		}
	}
	if !trailingSep {
		calls = append(calls, printCall{"Newline()", true})
	}
	if out == screenPrinter {
		calls = holdPrint(calls)
	}
	for _, c := range calls {
		g.writeLinef("%s.%s", out, c.code)
	}
}

// screenPrinter is the Go name of the Printer of PRINT without a file.
const screenPrinter = "rt.Out"

// printCall is a call of a method of a Printer. quiet is that of its arguments,
// see isQuiet.
type printCall struct {
	code  string
	quiet bool
}

// holdPrint adds the calls that make a PRINT statement write its text at once.
// The text appears before the program calculates an argument that is not quiet.
func holdPrint(calls []printCall) []printCall {
	var result []printCall
	holding := false
	for i, c := range calls {
		if holding && !c.quiet {
			result = append(result, printCall{"Show()", true})
			holding = false
		}
		if !holding && i+1 < len(calls) && calls[i+1].quiet { // more text follows
			if c.quiet {
				result = append(result, printCall{"Hold()", true})
				holding = true
			} else if strings.HasPrefix(c.code, "Item(") {
				c.code, holding = "Hold"+c.code, true
			}
		}
		result = append(result, c)
	}
	if holding && calls[len(calls)-1].code != "Newline()" { // Newline shows the text
		result = append(result, printCall{"Show()", true})
	}
	return result
}

// quietFuncs are the built-in functions that only calculate a value.
var quietFuncs = map[string]bool{
	"ABS": true, "SGN": true, "INT": true, "FIX": true, "CEIL": true, "SQR": true,
	"EXP": true, "EXP2": true, "EXP10": true, "LOG": true, "LOG2": true, "LOG10": true,
	"SIN": true, "COS": true, "TAN": true, "ATN": true, "RND": true,
	"CINT": true, "CLNG": true, "CSNG": true, "CDBL": true,
	"LEFT$": true, "RIGHT$": true, "MID$": true, "LEN": true, "INSTR": true, "ASC": true,
	"CHR$": true, "STR$": true, "VAL": true, "HEX$": true, "OCT$": true, "BIN$": true,
	"UCASE$": true, "LCASE$": true, "LTRIM$": true, "RTRIM$": true, "TRIM$": true,
	"SPACE$": true, "STRING$": true, "LBOUND": true, "UBOUND": true,
	"MKI$": true, "MKL$": true, "MKS$": true, "MKD$": true,
	"CVI": true, "CVL": true, "CVS": true, "CVD": true,
	"TAB": true, "SPC": true, "POS": true,
}

// isQuiet reports whether the program can calculate e without a call of a
// procedure and without use of the screen, the keyboard or a file. An error is
// possible.
func (g *CodeGenerator) isQuiet(e ast.Expression) bool {
	quiet := true
	walkNodes(e, func(n any) bool {
		switch n := n.(type) {
		case *ast.FunctionCall:
			quiet = quiet && quietFuncs[strings.ToUpper(n.Name)] && !g.isFuncName(n.Name)
		case *ast.ArrayAccess:
			quiet = quiet && !g.isFuncName(n.Name+n.TypeSuffix)
		case *ast.Identifier:
			name := n.Name + n.TypeSuffix
			quiet = quiet && !strings.EqualFold(name, "INKEY$") && !g.isFuncName(name)
		}
		return quiet
	})
	return quiet
}

// emitPrintItem returns the call of a method of the Printer for the item expr of
// PRINT, or "" for none.
func (g *CodeGenerator) emitPrintItem(expr ast.Expression) string {
	switch e := expr.(type) {
	case *ast.StringLiteral:
		if e.Value == "" {
			return ""
		}
	case *ast.FunctionCall:
		if len(e.Args) != 1 {
			break
		}
		switch strings.ToUpper(e.Name) {
		case "TAB":
			return "Tab(" + g.intExpr(e.Args[0]) + ")"
		case "SPC":
			return "Spc(" + g.intExpr(e.Args[0]) + ")"
		}
	}
	return "Item(" + g.emitPrintable(expr) + ")"
}

// emitPrintable emits expr for the runtime functions that choose the text of a
// number by its Go type: float32 is SINGLE and float64 is DOUBLE.
func (g *CodeGenerator) emitPrintable(expr ast.Expression) string {
	val := g.operand(expr, g.emitExpr(expr))
	goType := g.goTypeForExpr(expr)
	if isRecordType(goType) {
		g.fail(expr.Pos(), "type mismatch: a record cannot be used as a value")
	}
	if goType == "float64" && !g.isDouble(expr) {
		return g.convertTo("float32", val, expr)
	}
	if onlyLiterals(expr) && (goType == "float32" || goType == "float64") {
		return g.convertTo(goType, val, expr) // an untyped constant can be an int
	}
	return g.checkedValue(expr, val)
}

// isDouble reports whether BASIC calculates expr as DOUBLE. For goTypeForExpr
// all results of / and ^ on integers and of the math functions are float64, but
// in BASIC they are SINGLE if no operand is DOUBLE. LONG counts as DOUBLE here,
// because a SINGLE cannot hold all its digits.
func (g *CodeGenerator) isDouble(expr ast.Expression) bool {
	switch e := expr.(type) {
	case *ast.GroupExpr:
		return g.isDouble(e.Inner)
	case *ast.UnaryExpr:
		return g.isDouble(e.Operand)
	case *ast.BinaryExpr:
		// \ MOD AND OR ... of SINGLE operands give a small number in most programs:
		// X + (Y MOD 4) stays SINGLE.
		return goComparison(e.Operator) == "" && (g.isDouble(e.Left) || g.isDouble(e.Right))
	case *ast.Identifier:
		switch strings.ToUpper(e.Name + e.TypeSuffix) {
		case "TIMER", "ERR", "ERL", "ERADR", "FREEFILE":
			return false
		}
	case *ast.FunctionCall:
		switch strings.ToUpper(e.Name) {
		case "TIMER", "POINT", "PMAP", "ERR", "ERL", "ERADR", "FREEFILE", "EOF", "PEEK", "INP", "PEN", "STICK", "STRIG", "SCREEN":
			return false
		case "ABS", "INT", "FIX", "CEIL", "SQR", "EXP", "EXP2", "EXP10",
			"LOG", "LOG2", "LOG10", "SIN", "COS", "TAN", "ATN":
			return len(e.Args) > 0 && g.isDouble(e.Args[0])
		}
	}
	t := g.goTypeForExpr(expr)
	return t == "float64" || t == "int32"
}

// ---------------------------------------------------------------------------
// LET (assignment)
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitLet(s *ast.LetStatement) {
	upperName := strings.ToUpper(s.Name.Name)

	// An assignment to the name of the current function sets its result. The
	// value of a CALL statement (see below) has the position of the name.
	fc, isCall := s.Value.(*ast.FunctionCall)
	isCall = isCall && strings.EqualFold(fc.Name, s.Name.Name) && fc.BasePos == s.Name.BasePos
	if !isCall && g.isResultVar(s.Name) {
		if g.funcRetType == "string" {
			g.writeLinef("%s = %s", g.funcRetVar, g.emitExpr(s.Value))
		} else {
			g.writeLinef("%s = %s", g.funcRetVar, g.convertTo(g.funcRetType, g.emitExpr(s.Value), s.Value))
		}
		return
	}

	// CALL statements are parsed as LetStatement where LHS name == RHS FunctionCall name.
	// Detect this pattern and emit a plain function call (discarding the return value)
	// rather than an assignment, to avoid "declared and not used" compile errors.
	if fc, ok := s.Value.(*ast.FunctionCall); ok {
		if upperName == strings.ToUpper(fc.Name) && s.Name.TypeSuffix == "" {
			args := make([]string, 0, len(fc.Args))
			end := g.orderScope(fc.Args)
			for _, a := range fc.Args {
				args = append(args, g.emitExpr(a))
			}
			defer end()
			// Apply coercion (including by-ref pointer wrapping) for SUB/FUNCTION calls.
			var copies []refCopy
			if g.program != nil && g.subFuncNames[strings.ToUpper(fc.Name)] {
				args, copies = g.coerceCallArgs(fc, args)
			}
			g.writeLine(g.wrapCall(fc.Name, args, copies))
			return
		}
	}

	name := mangleName(s.Name.Name + s.Name.TypeSuffix)
	goT := g.scalarType(s.Name.Name + s.Name.TypeSuffix)

	// For string type, don't wrap with a type cast (Go doesn't allow string(expr)
	// on non-byte-slice values; string concatenation and fmt.Sprint handle coercion).
	// A record is copied: Go copies structs by value, as BASIC does.
	if g.isRecordCopy(s.BasePos, goT, s.Value) || goT == "string" {
		val := g.fixValue(s.Name, g.emitExpr(s.Value))
		if g.paramsByRef[name] {
			g.writeLinef("*%s = %s", name, val)
			return
		}
		g.use(name, goT)
		g.writeLinef("%s = %s", name, val)
		return
	}

	val := g.emitExpr(s.Value)
	if g.paramsByRef[name] {
		g.writeLinef("*%s = %s", name, g.convertTo(goT, val, s.Value))
		return
	}
	g.use(name, goT)
	// Cast the value to the variable's type to handle mismatches between
	// BASIC's implicit coercions and Go's strict typing.
	g.writeLinef("%s = %s", name, g.convertTo(goT, val, s.Value))
}

// ---------------------------------------------------------------------------
// RANDOMIZE
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitRandomize(s *ast.RandomizeStatement) {
	g.needRng = true
	if s.Seed != nil {
		seed := g.emitExpr(s.Seed)
		g.writeLinef("rng.Randomize(float64(%s))", seed)
	} else {
		g.writeLine("rng.Randomize(rt.Timer())")
	}
}

// ---------------------------------------------------------------------------
// Array assignment
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitArrayAssignment(s *ast.ArrayAssignment) {
	arrName := g.useArray(s.Array.Name+s.Array.TypeSuffix, len(s.Array.Indices))
	index := g.indexCode(arrName, s.Array.Indices)
	// Cast value to the array element type to prevent Go type mismatches.
	elemType, val := g.arrayElemType(s.Array.Name+s.Array.TypeSuffix), g.emitExpr(s.Value)
	if !g.isRecordCopy(s.BasePos, elemType, s.Value) {
		val = g.convertTo(elemType, val, s.Value)
	}
	g.writeLinef("%s%s = %s", g.arrayRef(arrName), index, g.fixValue(s.Array, val))
}

// ---------------------------------------------------------------------------
// SWAP, INCR, DECR
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitSwap(s *ast.SwapStatement) {
	a := g.emitExpr(s.Var1)
	b := g.emitExpr(s.Var2)
	if g.goTypeForExpr(s.Var1) != g.goTypeForExpr(s.Var2) {
		g.fail(s.BasePos, "type mismatch: SWAP requires two variables of the same type")
	}
	if isScalar(s.Var1) && isScalar(s.Var2) {
		g.writeLinef("%s, %s = %s, %s", a, b, g.fixValue(s.Var1, b), g.fixValue(s.Var2, a))
		return
	}
	// The index of an element can call a function: evaluate it only once.
	g.writeLinef("{ p_, q_ := &%s, &%s; *p_, *q_ = %s, %s }", a, b, g.fixValue(s.Var1, "*q_"), g.fixValue(s.Var2, "*p_"))
}

// isScalar reports whether e is the name of a variable, without an index.
func isScalar(e ast.Expression) bool {
	_, ok := e.(*ast.Identifier)
	return ok
}

// emitMidAssign emits the MID$ statement.
func (g *CodeGenerator) emitMidAssign(s *ast.MidAssignStatement) {
	target := g.emitExpr(s.Target)
	length := "-1"
	if s.Length != nil {
		length = g.notNegative(s.Length)
	}
	args := fmt.Sprintf("%s, %s, %s", g.bitOperand(s.Start, g.value(s.Start)), length, g.value(s.Value))
	if g.hasField {
		g.needFileManager = true
		g.writeLinef("fm.MidVar(&%s, %s)", target, args)
		return
	}
	if isScalar(s.Target) {
		g.writeLinef("%s = rt.MidSet(%s, %s)", target, target, args)
		return
	}
	g.writeLinef("{ p_ := &%s; *p_ = rt.MidSet(*p_, %s) }", target, args) // as in emitSwap
}

// emitDelay emits DELAY and SLEEP.
func (g *CodeGenerator) emitDelay(s *ast.DelayStatement) {
	switch {
	case s.Seconds == nil:
		g.writeLine("rt.SleepKey()")
	case s.IsSleep:
		g.writeLinef("rt.Sleep(float64(%s))", g.emitExpr(s.Seconds))
	default:
		g.writeLinef("rt.Delay(float64(%s))", g.emitExpr(s.Seconds))
	}
}

func (g *CodeGenerator) emitIncr(s *ast.IncrStatement) {
	g.emitIncrBy(s.Variable, s.Amount, "+")
}

func (g *CodeGenerator) emitDecr(s *ast.DecrStatement) {
	g.emitIncrBy(s.Variable, s.Amount, "-")
}

// ---------------------------------------------------------------------------
// ERASE
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitErase(s *ast.EraseStatement) {
	for _, name := range s.Names {
		mn := g.useArray(name, 0)
		g.emitResetArray(mn, "ERASE")
		typ, length := g.findArrayDecl(name)
		g.fixNew(mn, typ, length, g.arrayDimsOf(mn))
	}
}

// ---------------------------------------------------------------------------
// Labels and line numbers
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitLineNumber(s *ast.LineNumberStatement) {
	g.lastLine = s.Number
	if g.handlers != nil && g.handlers.lines {
		defer g.writeLinef("errState.Line = %d // for ERL", s.Number)
	}
	// Only emit the label if it is the target of a GOTO or GOSUB.
	// Go treats unused labels as compile errors, so emitting unreferenced
	// line-number labels (which BASIC programs often have for every line)
	// would make the output fail to compile.
	key := fmt.Sprintf("%d", s.Number)
	if !g.referencedLabels[key] {
		return
	}
	label := "line_" + key
	if g.indent > 0 {
		old := g.indent
		g.indent = 0
		g.writeLinef("%s:", label)
		g.indent = old
	} else {
		g.writeLinef("%s:", label)
	}
	g.writeLinef("if false { goto %s }", label) // Go rejects unused labels
}

func (g *CodeGenerator) emitLabel(s *ast.LabelStatement) {
	// Same as above: only emit if referenced.
	key := strings.ToUpper(s.Name)
	if !g.referencedLabels[key] {
		return
	}
	label := g.labelName(s.Name)
	if g.indent > 0 {
		old := g.indent
		g.indent = 0
		g.writeLinef("%s:", label)
		g.indent = old
	} else {
		g.writeLinef("%s:", label)
	}
	g.writeLinef("if false { goto %s }", label) // Go rejects unused labels
}

func (g *CodeGenerator) emitRem(s *ast.RemStatement) {
	// Go source is UTF-8 without NUL characters and byte order marks.
	text := strings.NewReplacer("\x00", "", "\ufeff", "").Replace(strings.ToValidUTF8(s.Text, "?"))
	g.writeLinef("// %s", text)
}

// emitRestore emits the RESTORE statement (reset dataIdx).
// If a label is specified, sets dataIdx to the position of that label's DATA.
func (g *CodeGenerator) emitRestore(s *ast.RestoreStatement) {
	if s.Target != "" {
		key := strings.ToUpper(s.Target)
		if idx, ok := g.dataLabelMap[key]; ok {
			g.writeLinef("dataIdx = %d // RESTORE %s", idx, s.Target)
			return
		}
	}
	g.writeLine("dataIdx = 0 // RESTORE")
}

// emitTypeBlock emits a TYPE block as a Go struct definition.
func (g *CodeGenerator) emitTypeBlock(s *ast.TypeBlockStatement) {
	// TYPE blocks are emitted as package-level struct definitions.
	// Since they must be at package level, write to funcBuf.
	g.funcWriteLinef(0, "type %s struct {", goTypeName(s.Name))
	for _, f := range s.Fields {
		goT := g.goTypeForParamType(f.TypeName, f.Name)
		g.funcWriteLinef(1, "%s %s", mangleName(f.Name), goT)
	}
	g.funcWriteLine(0, "}")
	g.funcWriteLine(0, "")
	g.emitFixMethod(s)
}

// emitOnComputedGoto emits an ON expr GOTO t1, t2, ... as a series of if/goto.
// The target label names are converted using labelName() to match the emitted labels.
func (g *CodeGenerator) emitOnComputedGoto(s *ast.OnComputedGotoStatement) {
	idx := "rt.OnIndex(" + g.bitOperand(s.Expr, g.emitExpr(s.Expr)) + ")"
	g.writeLine("{")
	g.indent++
	if g.trapping {
		idx = g.emitTrappedInt(idx)
	}
	g.writeLinef("_on_idx := %s", idx)
	for i, t := range s.Targets {
		g.writeLinef("if _on_idx == %d { goto %s }", i+1, g.labelName(t))
	}
	g.indent--
	g.writeLine("}")
}

// emitEnd ends the program with the Go statement exit. With wait, a window stays open
// until the user has seen the last picture.
func (g *CodeGenerator) emitEnd(wait bool, exit string) {
	g.imports["os"] = true
	g.writeLinef("rt.EndProgram(%t)", wait)
	g.writeLine(exit)
}
