package vm

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
	"github.com/loabletech/go-basic/runtime"
)

// ---------------------------------------------------------------------------
// Expression compilation — post-order traversal of the expression tree
//
// Every expression in a stack-based VM is compiled into a sequence of
// "push / operate" instructions that leaves exactly one value on the stack:
//
//   Literal      → OpPush <constant-pool-index>
//   Variable     → OpLoad <variable-index>
//   a + b        → [compile a] [compile b] OpAdd
//   f(x)         → [compile x] OpBuiltin <id>   (or OpCall for user functions)
//   (a + b) * c  → [compile a] [compile b] OpAdd [compile c] OpMul
//
// This is called "post-order traversal" because the operator instruction is
// emitted AFTER both operand sub-trees have been compiled.  The tree for
// (a + b) * c looks like:
//
//                  *
//                 / \
//                +   c
//               / \
//              a   b
//
// Post-order visits: a → b → (+) → c → (*).
// That produces exactly the bytecode sequence above, where each operator
// finds its operands already waiting on the stack.
//
// Because expressions are compiled recursively and each sub-expression leaves
// its result on the stack, the operands for any operator are always sitting
// on top of the stack in the correct order when the operator's opcode is
// reached.  This is why operand stacks and recursive descent compile so
// naturally together — no separate "shunting-yard" or precedence climbing is
// needed; the AST already encodes the correct evaluation order.
// ---------------------------------------------------------------------------

// compileExpression compiles one AST expression node, emitting zero or more
// instructions.  On completion, exactly one Value will have been added to the
// VM's operand stack (the expression's result).
func (c *Compiler) compileExpression(expr ast.Expression) {
	if rec := c.recordOf(expr); rec != "" {
		c.addError("type mismatch: a %s record cannot be used as a value at line %d", rec, expr.Pos().Line)
		return
	}
	if expr == nil {
		return
	}

	switch e := expr.(type) {
	case *ast.NumberLiteral:
		c.compileNumberLiteral(e)
	case *ast.StringLiteral:
		idx := c.addConstant(StringVal(e.Value))
		c.emit(OpPush, idx, e.Pos().Line)
	case *ast.Identifier:
		name := e.Name + e.TypeSuffix
		// Check if this is a compile-time CONST before falling through to a variable.
		if v, ok := c.constMap[strings.ToUpper(name)]; ok {
			idx := c.addConstant(v)
			c.emit(OpPush, idx, e.Pos().Line)
			return
		}
		// RND, TIMER, DATE$, ... need no parentheses.
		if id, ok := bareBuiltin(name); ok {
			c.compileBuiltin(id, strings.ToUpper(name), nil, e.Pos().Line)
			return
		}
		// A function without parameters is called without parentheses.
		if p := c.findBareProc(name); p != nil {
			c.compileCall(p, name, nil, e.Pos().Line)
			return
		}
		idx := c.getVarIndex(name)
		c.emit(OpLoad, idx, e.Pos().Line)
	case *ast.BinaryExpr:
		c.compileBinaryExpr(e)
	case *ast.UnaryExpr:
		c.compileUnaryExpr(e)
	case *ast.GroupExpr:
		c.compileExpression(e.Inner)
	case *ast.FunctionCall:
		c.compileFunctionCall(e)
	case *ast.ArrayAccess:
		c.compileArrayAccess(e)
	case *ast.FnCallExpression:
		c.compileFnCallExpr(e)
	case *ast.FieldAccessExpression:
		c.compileFieldAccessExpr(e)
	default:
		c.addError("unsupported expression type %T", expr)
	}
}

func (c *Compiler) compileNumberLiteral(n *ast.NumberLiteral) {
	var v Value
	if n.NumType == ast.NumInt || n.NumType == ast.NumLong {
		v = IntVal(int64(n.Value))
	} else {
		v = FloatVal(n.Value)
	}
	idx := c.addConstant(v)
	c.emit(OpPush, idx, n.Pos().Line)
}

// compileBinaryExpr compiles a binary (two-operand) expression.
//
// Operator-to-opcode mapping:
// After both operands are on the stack the operator string is mapped to a
// single opcode.  Every arithmetic, relational, and logical operator in BASIC
// has a dedicated opcode (OpAdd, OpEq, OpAnd, …) so the VM can implement each
// operation in a tight native Go switch with no string comparisons at runtime.
// All the string-to-opcode translation happens here, once, at compile time —
// this is one of the key performance advantages of compilation over
// interpretation.
//
// Left-before-right emission:
// The left operand is compiled first so it lands below the right operand on
// the stack.  When the VM pops two values, TOS is the right operand and NOS
// is the left, which is the correct order for non-commutative operators:
//
//	compile a → stack: [a]
//	compile b → stack: [a, b]
//	OpSub     → pops b (TOS), pops a (NOS), pushes a-b
func (c *Compiler) compileBinaryExpr(e *ast.BinaryExpr) {
	line := e.Pos().Line

	c.compileExpression(e.Left)
	c.compileExpression(e.Right)

	switch strings.ToUpper(e.Operator) {
	case "+":
		c.emit(OpAdd, 0, line)
	case "-":
		c.emit(OpSub, 0, line)
	case "*":
		c.emit(OpMul, 0, line)
	case "/":
		c.emit(OpDiv, 0, line)
	case "\\":
		c.emit(OpIDiv, 0, line)
	case "MOD":
		c.emit(OpMod, 0, line)
	case "^":
		c.emit(OpPow, 0, line)
	case "=":
		c.emit(OpEq, 0, line)
	case "<>", "><":
		c.emit(OpNe, 0, line)
	case "<":
		c.emit(OpLt, 0, line)
	case ">":
		c.emit(OpGt, 0, line)
	case "<=", "=<":
		c.emit(OpLe, 0, line)
	case ">=", "=>":
		c.emit(OpGe, 0, line)
	case "AND":
		c.emit(OpAnd, 0, line)
	case "OR":
		c.emit(OpOr, 0, line)
	case "XOR":
		c.emit(OpXor, 0, line)
	case "EQV":
		c.emit(OpEqv, 0, line)
	case "IMP":
		c.emit(OpImp, 0, line)
	default:
		c.addError("unsupported binary operator %q at line %d", e.Operator, line)
	}
}

func (c *Compiler) compileUnaryExpr(e *ast.UnaryExpr) {
	line := e.Pos().Line

	// Optimization: fold constant negation.
	if e.Operator == "-" {
		if num, ok := e.Operand.(*ast.NumberLiteral); ok {
			var v Value
			if num.NumType == ast.NumInt || num.NumType == ast.NumLong {
				v = IntVal(-int64(num.Value))
			} else {
				v = FloatVal(-num.Value)
			}
			idx := c.addConstant(v)
			c.emit(OpPush, idx, line)
			return
		}
	}

	c.compileExpression(e.Operand)

	switch strings.ToUpper(e.Operator) {
	case "-":
		c.emit(OpNeg, 0, line)
	case "NOT":
		c.emit(OpNot, 0, line)
	default:
		c.addError("unsupported unary operator %q at line %d", e.Operator, line)
	}
}

// ---------------------------------------------------------------------------
// Function calls (built-in and user-defined)
// ---------------------------------------------------------------------------

// builtinMap maps upper-cased function names to BuiltinID.
var builtinMap = map[string]BuiltinID{
	"ABS":     BuiltinAbs,
	"SGN":     BuiltinSgn,
	"INT":     BuiltinInt,
	"FIX":     BuiltinFix,
	"CEIL":    BuiltinCeil,
	"SQR":     BuiltinSqr,
	"EXP":     BuiltinExp,
	"EXP2":    BuiltinExp2,
	"EXP10":   BuiltinExp10,
	"LOG":     BuiltinLog,
	"LOG2":    BuiltinLog2,
	"LOG10":   BuiltinLog10,
	"SIN":     BuiltinSin,
	"COS":     BuiltinCos,
	"TAN":     BuiltinTan,
	"ATN":     BuiltinAtn,
	"CINT":    BuiltinCint,
	"CLNG":    BuiltinClng,
	"CSNG":    BuiltinCsng,
	"CDBL":    BuiltinCdbl,
	"RND":     BuiltinRnd,
	"LEFT$":   BuiltinLeft,
	"RIGHT$":  BuiltinRight,
	"MID$":    BuiltinMid,
	"LEN":     BuiltinLen,
	"ASC":     BuiltinAsc,
	"CHR$":    BuiltinChr,
	"STR$":    BuiltinStr,
	"VAL":     BuiltinVal,
	"INSTR":   BuiltinInstr,
	"UCASE$":  BuiltinUCase,
	"LCASE$":  BuiltinLCase,
	"LTRIM$":  BuiltinLTrim,
	"RTRIM$":  BuiltinRTrim,
	"TRIM$":   BuiltinTrim,
	"SPACE$":  BuiltinSpace,
	"STRING$": BuiltinString,
	"HEX$":    BuiltinHex,
	"OCT$":    BuiltinOct,
	"BIN$":    BuiltinBin,
	"MKI$":    BuiltinMki,
	"MKL$":    BuiltinMkl,
	"MKS$":    BuiltinMks,
	"MKD$":    BuiltinMkd,
	"CVI":     BuiltinCvi,
	"CVL":     BuiltinCvl,
	"CVS":     BuiltinCvs,
	"CVD":     BuiltinCvd,
	"TAB":     BuiltinTab,
	"SPC":     BuiltinSpc,

	"TIMER":    BuiltinTimer,
	"DATE$":    BuiltinDate,
	"TIME$":    BuiltinTime,
	"INKEY$":   BuiltinInkey,
	"COMMAND$": BuiltinCommand,
	"ENVIRON$": BuiltinEnviron,
	"ERR":      BuiltinErr,
	"ERL":      BuiltinErl,
	"EOF":      BuiltinEOF,
	"LOF":      BuiltinLof,
	"POINT":    BuiltinPoint,
	"FRE":      BuiltinFre,
	"PEEK":     BuiltinPeek,
	"FREEFILE": BuiltinFreefile,
	"LOC":      BuiltinLoc,
	"SEEK":     BuiltinSeek,

	"INPUT$": builtinInputChars,
	"POS":    builtinPos,
	"CSRLIN": builtinCsrlin,
}

// builtinArgs holds the minimum and maximum argument count of the built-in
// functions that do not take exactly one argument.
var builtinArgs = map[BuiltinID][2]int{
	BuiltinRnd:     {0, 1},
	BuiltinLeft:    {2, 2},
	BuiltinRight:   {2, 2},
	BuiltinMid:     {2, 3},
	BuiltinInstr:   {2, 3},
	BuiltinString:  {2, 2},
	BuiltinTimer:   {0, 0},
	BuiltinDate:    {0, 0},
	BuiltinTime:    {0, 0},
	BuiltinInkey:   {0, 0},
	BuiltinCommand: {0, 0},
	BuiltinErr:     {0, 0},
	BuiltinErl:     {0, 0},
	BuiltinPoint:   {2, 2},

	BuiltinFreefile: {0, 0},

	builtinInputChars: {1, 2},
	builtinCsrlin:     {0, 0},
}

// bareBuiltin finds a built-in function that can be used without arguments.
func bareBuiltin(name string) (BuiltinID, bool) {
	id, ok := builtinMap[strings.ToUpper(name)]
	if !ok {
		return 0, false
	}
	n, ok := builtinArgs[id]
	return id, ok && n[0] == 0
}

// compileBuiltin emits a call of a built-in function.  execBuiltin always pops the
// maximum number of arguments, so defaults are pushed for the missing ones.
func (c *Compiler) compileBuiltin(id BuiltinID, name string, args []ast.Expression, line int) {
	n, ok := builtinArgs[id]
	if !ok {
		n = [2]int{1, 1}
	}
	if len(args) < n[0] || len(args) > n[1] {
		want := strconv.Itoa(n[0])
		if n[1] > n[0] {
			want += " to " + strconv.Itoa(n[1])
		}
		c.addError("%s expects %s argument(s), got %d at line %d", name, want, len(args), line)
		return
	}
	// The optional argument of INSTR is the first one.
	if id == BuiltinInstr && len(args) == 2 {
		c.emit(OpPush, c.addConstant(IntVal(1)), line)
	}
	for _, arg := range args {
		c.compileExpression(arg)
	}
	switch {
	case id == BuiltinMid && len(args) == 2:
		c.emit(OpPush, c.addConstant(IntVal(runtime.ToEnd)), line) // to the end of the string
	case id == builtinInputChars && len(args) == 1:
		c.emit(OpPush, c.addConstant(IntVal(keyboardFile)), line)
	case id == BuiltinRnd && len(args) == 0:
		c.emit(OpPush, c.addConstant(IntVal(1)), line)
	}
	c.emit(OpBuiltin, int32(id), line)
}

// compileFunctionCall compiles a function-call expression.
//
// Three categories of function calls are handled here:
//
//  1. Built-in functions (ABS, SQR, LEFT$, …):
//     Resolved at compile time via builtinMap (a static name→BuiltinID table).
//     Each argument expression is compiled in order so args land left-to-right
//     on the stack.  Then a single OpBuiltin <BuiltinID> instruction is emitted.
//     At runtime the VM pops all arguments, calls native Go code, and pushes
//     the result.  Using a numeric ID instead of a string name means dispatch is
//     an O(1) integer switch — no hash lookups during execution.
//
//  2. DEF FN functions (names starting with "FN"):
//     Compiled once, like a FUNCTION, and called with OpCall.  They differ in
//     scope: the body sees the global variables, only the parameters are local.
//
//  3. User-defined SUBs and FUNCTIONs:
//     Compiled to OpCall <addr>, where <addr> is the instruction index of the
//     function body.  If the body has not yet been compiled (forward reference),
//     addr is left as 0 and the instruction index is appended to subPatches so
//     it can be backpatched after the full program is compiled.
//     See compileCall for the passing of arguments.
func (c *Compiler) compileFunctionCall(fc *ast.FunctionCall) {
	line := fc.Pos().Line
	name := strings.ToUpper(fc.Name)

	// Check if this is a built-in function.
	if id, ok := builtinMap[name]; ok {
		if id == BuiltinLen && len(fc.Args) == 1 && c.recordOf(fc.Args[0]) != "" {
			c.compileRecordLen(c.recordOf(fc.Args[0]), line)
			return
		}
		c.compileBuiltin(id, name, fc.Args, line)
		return
	}

	if name == ast.UsingFunc {
		c.compileUsing(fc.Args, line)
		return
	}
	if name == "LBOUND" || name == "UBOUND" {
		c.compileBounds(name, fc.Args, line)
		return
	}

	p := lookupProc(c.defFns, name)
	if p == nil {
		p = lookupProc(c.procs, name)
	}
	c.compileCall(p, fc.Name, fc.Args, line)
}

// compileBounds compiles LBOUND(array[, dimension]) and UBOUND.
func (c *Compiler) compileBounds(name string, args []ast.Expression, line int) {
	if len(args) < 1 || len(args) > 2 {
		c.addError("%s expects 1 to 2 argument(s), got %d at line %d", name, len(args), line)
		return
	}
	if len(args) == 2 {
		c.compileExpression(args[1])
	} else {
		c.emit(OpPush, c.addConstant(IntVal(1)), line)
	}
	// An array of records is one array for each field; all have the same bounds.
	var param ast.Parameter
	var fields []ast.TypeField
	if rec := c.recVars[c.boundsArray(args[0])]; rec != "" {
		param.Type, fields = rec, c.flatFields(rec)[:1]
	}
	// UBOUND can be the first use of an array without DIM.
	if idx := c.boundsArray(args[0]); idx >= 0 && c.chunk.ArrayDims[idx] == 0 {
		c.markDims(idx, 1)
	}
	c.compileArrayArg(args[0], param, fields, name, line)
	id := builtinLBound
	if name == "UBOUND" {
		id = builtinUBound
	}
	c.emit(OpBuiltin, int32(id), line)
}

// boundsArray returns the variable index of the array in LBOUND or UBOUND, or -1.
func (c *Compiler) boundsArray(arg ast.Expression) int32 {
	switch a := arg.(type) {
	case *ast.Identifier:
		return c.getArrayIndex(a.Name + a.TypeSuffix)
	case *ast.ArrayAccess:
		return c.getArrayIndex(a.Name + a.TypeSuffix)
	}
	return -1
}

// isProcCall reports whether fc calls a SUB or FUNCTION, and not a built-in or a
// DEF FN function.
func (c *Compiler) isProcCall(fc *ast.FunctionCall) bool {
	name := strings.ToUpper(fc.Name)
	_, isBuiltin := builtinMap[name]
	return !isBuiltin && lookupProc(c.defFns, name) == nil && lookupProc(c.procs, name) != nil
}

func (c *Compiler) compileArrayAccess(aa *ast.ArrayAccess) {
	line := aa.Pos().Line
	name := aa.Name + aa.TypeSuffix

	// The parser emits *ast.ArrayAccess for any identifier-with-parentheses that
	// it does not recognise as a builtin or FN-prefixed function.  This means
	// user-defined FUNCTIONs (e.g. Factorial(n)) are initially parsed as array
	// accesses.  Detect this case and compile as a function call instead.
	if p := c.findArrayProc(name); p != nil {
		c.compileCall(p, name, aa.Indices, line)
		return
	}
	if len(aa.Indices) == 0 {
		c.addError("array %s() used without an index at line %d", name, line)
		return
	}

	nameIdx := c.getArrayIndex(name)
	for _, idx := range aa.Indices {
		c.compileExpression(idx)
	}
	c.markDims(nameIdx, len(aa.Indices))
	c.emit(OpLoadArray, nameIdx, line)
}

// ---------------------------------------------------------------------------
// Utility
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// DEF FN call
// ---------------------------------------------------------------------------

// compileFnCallExpr compiles a DEF FN call (FN name(args) syntax).
func (c *Compiler) compileFnCallExpr(e *ast.FnCallExpression) {
	line := e.Pos().Line
	name := strings.ToUpper(e.Name)

	c.compileCall(lookupProc(c.defFns, name), name, e.Args, line)
}

// ---------------------------------------------------------------------------
// TYPE field access — flat variable mangling
// ---------------------------------------------------------------------------

// compileFieldAccessExpr compiles a TYPE record field read using flat variable
// mangling: "var.field" is stored as a separate VM global "var.field".
// The fields of an array of records are arrays; see compile_records.go.
func (c *Compiler) compileFieldAccessExpr(e *ast.FieldAccessExpression) {
	line := e.Pos().Line
	ref, ok := c.fieldRef(e)
	if !ok {
		return // fieldRef has reported it
	}
	for _, idx := range ref.indices {
		c.compileExpression(idx)
	}
	c.emit(ref.op(OpLoad, OpLoadArray), ref.idx, line)
}

// isWholeNumber reports whether f has no fractional part.
func isWholeNumber(f float64) bool {
	return f == math.Trunc(f) && !math.IsInf(f, 0) && !math.IsNaN(f)
}

// isConstExpr reports whether e has only literals, named constants and operators,
// and with calls also built-in functions.  A bound that was left out is constant.
func (c *Compiler) isConstExpr(e ast.Expression, calls bool) bool {
	switch e := e.(type) {
	case nil, *ast.NumberLiteral, *ast.StringLiteral:
		return true
	case *ast.Identifier:
		_, ok := c.constMap[strings.ToUpper(e.Name+e.TypeSuffix)]
		return ok
	case *ast.GroupExpr:
		return c.isConstExpr(e.Inner, calls)
	case *ast.UnaryExpr:
		return c.isConstExpr(e.Operand, calls)
	case *ast.BinaryExpr:
		return c.isConstExpr(e.Left, calls) && c.isConstExpr(e.Right, calls)
	case *ast.FunctionCall:
		for _, arg := range e.Args {
			calls = calls && c.isConstExpr(arg, calls)
		}
		_, ok := builtinMap[strings.ToUpper(e.Name)]
		return ok && calls
	}
	return false
}

// evalConstExpr evaluates the value of a CONST at compile time: it compiles the
// expression, which may use earlier constants, into a chunk of its own and runs it.
// The type suffix of name, if any, converts the value.
func (c *Compiler) evalConstExpr(name string, expr ast.Expression) (Value, error) {
	if !c.isConstExpr(expr, true) {
		return Value{}, errors.New("the value is not a constant expression")
	}
	sub := NewCompiler(nil)
	sub.constMap = c.constMap
	sub.compileExpression(expr)
	if last := name[len(name)-1]; strings.IndexByte(typeSuffixes, last) >= 0 {
		sub.emit(OpConvert, int32(last), expr.Pos().Line)
	}
	if len(sub.errors) > 0 {
		return Value{}, errors.New(sub.errors[0])
	}
	machine := NewVM(sub.chunk)
	if err := machine.Run(); err != nil {
		return Value{}, err
	}
	return machine.pop(), nil
}
