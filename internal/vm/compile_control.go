package vm

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// GOTO / GOSUB
// ---------------------------------------------------------------------------

func (c *Compiler) compileGoto(s *ast.GotoStatement) {
	c.emitBranch(OpJmp, s.Target, s.Pos().Line)
}

func (c *Compiler) compileGosub(s *ast.GosubStatement) {
	c.emitBranch(OpGosub, s.Target, s.Pos().Line)
}

// ---------------------------------------------------------------------------
// READ / RESTORE
// ---------------------------------------------------------------------------

func (c *Compiler) compileRead(s *ast.ReadStatement) {
	line := s.Pos().Line
	if s.IsInput {
		c.compileInput(s)
		return
	}
	for _, v := range s.Variables {
		isStr := c.isStringTarget(v)
		c.compileStoreTo(v, "READ", line, func() {
			c.emit(OpRead, -1, line)
			if !isStr {
				c.emit(OpBuiltin, int32(builtinDataNumber), line)
			}
			c.emitParse(isStr, line)
		})
	}
}

// compileStoreTo assigns to a variable, a record field or an array element.
// value emits the code that pushes the new value.
func (c *Compiler) compileStoreTo(target ast.Expression, stmt string, line int, value func()) {
	switch t := target.(type) {
	case *ast.Identifier:
		value()
		c.emit(OpStore, c.getVarIndex(t.Name+t.TypeSuffix), line)
		return
	case *ast.FieldAccessExpression:
		if ref, ok := c.fieldRef(t); ok {
			for _, idx := range ref.indices {
				c.compileExpression(idx)
			}
			value()
			c.emit(ref.op(OpStore, OpStoreArray), ref.idx, line)
			return
		}
	case *ast.ArrayAccess:
		if len(t.Indices) > 0 {
			for _, idx := range t.Indices {
				c.compileExpression(idx)
			}
			value()
			nameIdx := c.getArrayIndex(t.Name + t.TypeSuffix)
			c.markDims(nameIdx, len(t.Indices))
			c.emit(OpStoreArray, nameIdx, line)
			return
		}
	}
	c.addError("%s target must be a variable at line %d", stmt, line)
}

func (c *Compiler) compileRestore(s *ast.RestoreStatement) {
	line := s.Pos().Line
	if s.Target == "" {
		c.emit(OpRestore, -1, line)
		return
	}
	// DATA is global: a procedure may also use the labels of the main program.
	idx, ok := c.dataLabels[c.labelKey(s.Target)]
	if !ok {
		idx, ok = c.dataLabels[labelKey("", s.Target)]
	}
	if !ok {
		c.addError("undefined label %q in RESTORE at line %d", s.Target, line)
		return
	}
	c.emit(OpRestore, int32(idx), line)
}

// ---------------------------------------------------------------------------
// DIM
// ---------------------------------------------------------------------------

func (c *Compiler) compileDim(s *ast.DimStatement) {
	line := s.Pos().Line
	for _, d := range s.Declarations {
		c.compileDimDecl(d, true, line)
	}
}

// compileDimDecl compiles one declaration of DIM or REDIM. keepStatic is false for
// REDIM: a DIM does not clear a static array that exists already.
func (c *Compiler) compileDimDecl(d ast.DimDecl, keepStatic bool, line int) {
	name := d.Name + d.TypeSuffix
	idx := c.getVarIndex(name)
	if len(d.Dimensions) > 0 {
		idx = c.getArrayIndex(name)
	}
	c.declareType(idx, d.ElementType)
	c.declareFixed(idx, d)
	if len(d.Dimensions) == 0 {
		if c.proc != nil {
			delete(c.constMap, strings.ToUpper(name)) // hidden by the variable
		}
		return
	}
	if rec := c.recVars[idx]; rec != "" {
		for _, f := range c.flatFields(rec) {
			field := c.fieldIndex(strings.ToUpper(name)+arrayMark, strings.ToUpper(f.Name))
			c.compileDimArray(d, field, keepStatic, line)
		}
		return
	}
	c.compileDimArray(d, idx, keepStatic, line)
}

func (c *Compiler) compileDimArray(d ast.DimDecl, idx int32, keepStatic bool, line int) {
	hasLower := c.optionBase != 0
	dynamic := !keepStatic || d.IsDynamic
	for _, dim := range d.Dimensions {
		hasLower = hasLower || dim.Lower != nil
		dynamic = dynamic || !c.isConstExpr(dim.Lower, false) || !c.isConstExpr(dim.Upper, false)
	}
	for _, dim := range d.Dimensions {
		if dim.Lower != nil {
			c.compileExpression(dim.Lower)
		} else if hasLower {
			c.emit(OpPush, c.addConstant(IntVal(int64(c.optionBase))), line)
		}
		if dim.Upper != nil {
			c.compileExpression(dim.Upper)
		} else {
			c.emit(OpPush, c.addConstant(IntVal(10)), line)
		}
	}

	c.emit(OpPush, idx, line)
	op := OpDimArray
	if c.isLocal[idx] {
		op = OpDimArrayLocal
	}
	operand := int32(len(d.Dimensions))
	if c.typeOf(idx) == '$' {
		operand |= dimStringArray
	}
	// Static variables are global variables with the name "PROC:NAME".
	if keepStatic && c.proc != nil && strings.HasPrefix(c.chunk.Constants[idx].Str, c.proc.name+":") {
		operand |= dimKeepArray
	}
	if hasLower {
		operand |= dimLower
	}
	if dynamic {
		operand |= dimDynamic
	}
	c.emit(op, operand, line)
	c.emitFixArray(idx, line)
}

// ---------------------------------------------------------------------------
// Array assignment
// ---------------------------------------------------------------------------

func (c *Compiler) compileArrayAssignment(s *ast.ArrayAssignment) {
	line := s.Pos().Line
	if c.compileRecordCopy(s.Array, s.Value, line) {
		return
	}
	name := s.Array.Name + s.Array.TypeSuffix
	nameIdx := c.getArrayIndex(name)

	for _, idx := range s.Array.Indices {
		c.compileExpression(idx)
	}

	c.compileExpression(s.Value)
	c.markDims(nameIdx, len(s.Array.Indices))
	c.emit(OpStoreArray, nameIdx, line)
}

// ---------------------------------------------------------------------------
// SUB / FUNCTION / DEF FN declarations
// ---------------------------------------------------------------------------

// A forward declaration (DECLARE) has no code: collectDecls has registered it.

func (c *Compiler) compileSubDecl(s *ast.SubDeclaration) {
	if !s.IsForward {
		c.compileProc(c.procs, newProc(s.Name, procSub, s.Params), s.Body, nil, s.Pos().Line)
	}
}

func (c *Compiler) compileFunctionDecl(s *ast.FunctionDeclaration) {
	if !s.IsForward {
		p := newProc(s.Name, procFunction, s.Params)
		p.returnType = s.ReturnType
		c.compileProc(c.procs, p, s.Body, nil, s.Pos().Line)
	}
}

func (c *Compiler) compileDefFn(s *ast.DefFnDeclaration) {
	c.compileProc(c.defFns, newProc(s.Name, procDefFn, s.Params), s.Body, s.SingleLineExpr, s.Pos().Line)
}

// ---------------------------------------------------------------------------
// EXIT
// ---------------------------------------------------------------------------

// compileWithExit compiles an IF or SELECT block, which EXIT kind can leave.
func (c *Compiler) compileWithExit(kind string, compile func()) {
	c.pushLoop(kind, 0)
	compile()
	for _, jump := range c.popLoop().breakJumps {
		c.patchJump(jump)
	}
}

func (c *Compiler) compileExit(s *ast.ExitStatement) {
	line := s.Pos().Line

	switch strings.ToUpper(s.ExitType) {
	case "FOR":
		if info := c.findLoop("FOR"); info != nil {
			idx := c.emitJump(OpJmp, line)
			info.breakJumps = append(info.breakJumps, idx)
		} else {
			c.addError("EXIT FOR without FOR at line %d", line)
		}
	case "DO":
		if info := c.findLoop("DO"); info != nil {
			idx := c.emitJump(OpJmp, line)
			info.breakJumps = append(info.breakJumps, idx)
		} else {
			c.addError("EXIT DO without DO at line %d", line)
		}
	case "WHILE":
		if info := c.findLoop("WHILE"); info != nil {
			idx := c.emitJump(OpJmp, line)
			info.breakJumps = append(info.breakJumps, idx)
		} else {
			c.addError("EXIT WHILE without WHILE at line %d", line)
		}
	case "SELECT", "IF":
		kind := strings.ToUpper(s.ExitType)
		if info := c.findLoop(kind); info != nil {
			info.breakJumps = append(info.breakJumps, c.emitJump(OpJmp, line))
		} else {
			c.addError("EXIT %s outside of its block at line %d", kind, line)
		}
	case "LOOP": // leaves the innermost DO or WHILE loop
		for i := len(c.loopStack) - 1; i >= 0; i-- {
			if info := &c.loopStack[i]; info.loopType == "DO" || info.loopType == "WHILE" {
				info.breakJumps = append(info.breakJumps, c.emitJump(OpJmp, line))
				return
			}
		}
		c.addError("EXIT LOOP without a loop at line %d", line)
	case "SUB", "FUNCTION", "DEF":
		c.emitProcReturn(line)
	default:
		c.unsupported("EXIT "+s.ExitType, line)
	}
}

// ---------------------------------------------------------------------------
// SWAP
// ---------------------------------------------------------------------------

func (c *Compiler) compileSwap(s *ast.SwapStatement) {
	line := s.Pos().Line
	if rec := c.recordOf(s.Var1); rec != "" && rec == c.recordOf(s.Var2) {
		v1, v2 := c.fixIndexes(s.Var1), c.fixIndexes(s.Var2)
		for _, f := range c.flatFields(rec) {
			c.compileSwap(&ast.SwapStatement{BasePos: s.BasePos,
				Var1: &ast.FieldAccessExpression{BasePos: s.BasePos, Object: v1, Field: f.Name},
				Var2: &ast.FieldAccessExpression{BasePos: s.BasePos, Object: v2, Field: f.Name}})
		}
		return
	}
	ref1, ok1 := c.compileTargetRef(s.Var1, line)
	ref2, ok2 := c.compileTargetRef(s.Var2, line)
	if !ok1 || !ok2 {
		if c.recordOf(s.Var1) != c.recordOf(s.Var2) {
			c.addError("type mismatch: SWAP requires two variables of the same type at line %d", line)
			return
		}
		c.addError("SWAP requires two variables at line %d", line)
		return
	}
	if c.valueType(ref1.target) != c.valueType(ref2.target) {
		c.addError("type mismatch: SWAP requires two variables of the same type at line %d", line)
		return
	}
	// The stack holds [val1, val2]: store them in reverse order.
	c.storeRef(ref1, line)
	c.storeRef(ref2, line)
}

// storeRef stores the top of the stack where a preceding compileRefArg read it.
func (c *Compiler) storeRef(ref copyBack, line int) {
	if len(ref.indices) > 0 {
		// OpStoreArray needs the indexes below the value.
		tmp := c.newTemp("val")
		c.emit(OpStore, tmp, line)
		for _, idx := range ref.indices {
			c.emit(OpLoad, idx, line)
		}
		c.emit(OpLoad, tmp, line)
	}
	c.emit(ref.op, ref.target, line)
}

// ---------------------------------------------------------------------------
// INCR / DECR
// ---------------------------------------------------------------------------

func (c *Compiler) compileIncr(s *ast.IncrStatement) {
	c.compileIncrDecr("INCR", OpAdd, s.Variable, s.Amount, s.Pos().Line)
}

func (c *Compiler) compileDecr(s *ast.DecrStatement) {
	c.compileIncrDecr("DECR", OpSub, s.Variable, s.Amount, s.Pos().Line)
}

func (c *Compiler) compileIncrDecr(stmt string, op Opcode, target, amount ast.Expression, line int) {
	ref, ok := c.compileTargetRef(target, line)
	if !ok {
		c.addError("%s requires a variable at line %d", stmt, line)
		return
	}
	if amount != nil {
		c.compileExpression(amount)
	} else {
		c.emit(OpPush, c.addConstant(IntVal(1)), line)
	}
	c.emit(op, 0, line)
	c.storeRef(ref, line)
}

// compileOnComputedBranch emits a jump chain for ON expr GOTO/GOSUB:
//
//	[__on = expr, rounded]
//	OpLoad __on; OpPush i; OpEq      ← for each target i = 1, 2, ...
//	OpJmpFalse → next
//	branch to target i
//	OpJmp → end                      ← reached after the RETURN of a GOSUB
//	<next:> ...
//	<end:>
//
// The value is in a hidden variable and not on the stack, so a GOTO leaves
// nothing behind.
func (c *Compiler) compileOnComputedBranch(expr ast.Expression, targets []string, branchOp Opcode, line int) {
	if len(targets) == 0 {
		return // no labels — nothing to do
	}

	c.compileExpression(expr)
	c.emit(OpConvert, '%', line)
	c.emit(OpBuiltin, int32(builtinOnIndex), line)
	tmp := c.newTemp("on")
	c.emit(OpStore, tmp, line)

	var ends []int
	for i, label := range targets {
		c.emit(OpLoad, tmp, line)
		c.emit(OpPush, c.addConstant(IntVal(int64(i+1))), line)
		c.emit(OpEq, 0, line)
		next := c.emitJump(OpJmpFalse, line)
		c.emitBranch(branchOp, label, line)
		if branchOp == OpGosub {
			ends = append(ends, c.emitJump(OpJmp, line))
		}
		c.patchJump(next)
	}
	for _, j := range ends {
		c.patchJump(j)
	}
}
