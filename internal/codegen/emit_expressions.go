package codegen

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/semantic"
)

// ---------------------------------------------------------------------------
// Expression emitter – visitor pattern for expression nodes
//
// emitExpr() is the expression-side visitor.  It mirrors emitStatement() but
// returns a string instead of writing to the buffer directly.  This is the
// key architectural difference between statements and expressions in a
// tree-walking code generator:
//
//	Statement emitters  → write text to g.buf as a side effect (l-value
//	                       semantics: "do this").
//	Expression emitters → return a string that represents the value and can
//	                       be composed into a larger expression (r-value
//	                       semantics: "compute this").
//
// For example, emitPrint() calls g.emitExpr(expr) to get the Go string for
// each sub-expression, and writes a call of rt.Out.Item() with it.
//
// Recursion is the natural mechanism for nested expressions.  A BinaryExpr
// node calls emitExpr on both its Left and Right children, then wraps the
// results in parentheses with the mapped operator in the middle.  This
// bottom-up composition means deeply nested expressions like:
//
//	A * (B + C) ^ 2
//
// are correctly parenthesised in the output without any explicit precedence
// tracking — parentheses are inserted at every level.
//
// TUTORIAL — Statements vs. expressions in a tree-walking generator
//
// Understanding the statement/expression split is fundamental to code generation.
//
// Statements produce side effects (print to stdout, modify a variable, jump to
// a label). They are executed for what they DO. In the generator, statement
// emitters write directly to g.buf because their purpose is to contribute a
// complete line (or block) of Go code.
//
// Expressions produce values. They are evaluated for what they RETURN. In the
// generator, expression emitters return a Go source string that represents the
// value, allowing the caller to embed it anywhere a Go expression is needed:
//   - As an argument of rt.Out.Item()
//   - As the right-hand side of an assignment
//   - As a subexpression in a larger arithmetic expression
//
// This two-mode design is universal in tree-walking generators. The boundary
// between the two modes is: "will I write a complete statement, or will I be
// composed into a larger expression?" If the former, write to buf. If the
// latter, return a string.
//
// TUTORIAL — Recursive expression emission and operator precedence
//
// Consider A * (B + C) ^ 2 in BASIC. The parser builds this AST:
//
//   BinaryExpr{*,
//     Left:  Identifier{A},
//     Right: BinaryExpr{^,
//              Left:  GroupExpr{
//                       Inner: BinaryExpr{+, Left: Identifier{B}, Right: Identifier{C}}
//                     },
//              Right: NumberLiteral{2}
//            }
//   }
//
// emitExpr walks this bottom-up:
//   1. Identifier{A}        → "A"
//   2. Identifier{B}        → "B"
//   3. Identifier{C}        → "C"
//   4. BinaryExpr{+, B, C}  → "(B + C)"        (parentheses around every binary)
//   5. GroupExpr{...}       → "((B + C))"      (extra parens from GroupExpr)
//   6. NumberLiteral{2}     → "2"
//   7. BinaryExpr{^, ...}   → "rt.Pow(((B + C)), 2)"  (^ maps to rt.Pow)
//   8. BinaryExpr{*, A, ...}→ "(A * rt.Pow(((B + C)), 2))"
//
// The extra parentheses are harmless and ensure correctness — the Go compiler
// ignores redundant parens. This is safer than trying to track operator
// precedence manually across multiple levels.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitExpr(expr ast.Expression) string {
	if expr == nil {
		return "0"
	}
	defer g.orderScope(expr)()
	switch e := expr.(type) {
	case *ast.NumberLiteral:
		return formatGoNumber(e)
	case *ast.StringLiteral:
		return strconv.Quote(e.Value)
	case *ast.Identifier:
		return g.emitIdentifier(e)
	case *ast.BinaryExpr:
		return g.emitBinaryExpr(e)
	case *ast.UnaryExpr:
		return g.emitUnaryExpr(e)
	case *ast.FunctionCall:
		return g.emitFunctionCall(e)
	case *ast.ArrayAccess:
		return g.emitArrayAccess(e)
	case *ast.GroupExpr:
		return "(" + g.emitExpr(e.Inner) + ")"
	case *ast.FieldAccessExpression:
		// Struct/TYPE field access: obj.Field (maps directly to Go struct field)
		if rec := g.recordType(e.Object); rec != nil && g.recordField(e) == nil {
			g.fail(e.Pos(), "TYPE %s has no field %s", rec.Name, e.Field)
		}
		return g.emitExpr(e.Object) + "." + mangleName(e.Field)
	default:
		return "0 /* unknown expression */"
	}
}

// ---------------------------------------------------------------------------
// Identifier
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitIdentifier(id *ast.Identifier) string {
	// Some BASIC builtins are used without parentheses and look like plain
	// variable references to the parser. Detect them here and emit the correct
	// runtime calls instead of bare (undefined) variable names.
	switch strings.ToUpper(id.Name + id.TypeSuffix) {
	case "INKEY$":
		return "rt.Inkey()"
	case "DATE$":
		return "rt.DateStr()"
	case "TIME$":
		return "rt.TimeStr()"
	case "RND":
		g.needRng = true
		return "float32(rng.Rnd(1))"
	case "ERR":
		g.needErrState = true
		return "float64(errState.Err())"
	case "ERL":
		g.needErrState = true
		return "float64(errState.Erl())"
	case "CSRLIN":
		return "rt.Out.Row()"
	case "ERADR":
		return "float64(0) /* ERADR: not applicable in transpiled code */"
	case "TIMER":
		return "rt.Timer()"
	case "COMMAND$":
		return "rt.CommandStr()"
	case "FREEFILE":
		g.needFileManager = true
		return "float64(fm.FreeFile())"
	}
	if g.isSelfCall(id) {
		return mangleName(g.curFuncName) + "()"
	}
	if g.isResultVar(id) {
		return g.funcRetVar
	}
	// If this identifier matches a FUNCTION name (no parens), emit as call.
	// BASIC allows calling zero-arg functions without parentheses.
	// First try matching with a type suffix (e.g., "CalcDelay" → "CalcDelay!")
	// to get the correct mangled name including the suffix.
	if id.TypeSuffix == "" {
		for _, suf := range []string{"%", "$", "!", "#", "&"} {
			if g.subFuncNames[strings.ToUpper(id.Name)+suf] {
				return mangleName(id.Name+suf) + "()"
			}
		}
	}
	fullName := strings.ToUpper(id.Name + id.TypeSuffix)
	if g.subFuncNames[fullName] {
		return mangleName(id.Name+id.TypeSuffix) + "()"
	}
	mangledName := mangleName(id.Name + id.TypeSuffix)
	// If this identifier is a by-ref parameter, dereference the pointer.
	if g.paramsByRef[mangledName] {
		return "(*" + mangledName + ")"
	}
	g.use(mangledName, g.goTypeForIdent(id.Name+id.TypeSuffix))
	return mangledName
}

// isResultVar reports whether id is the result variable of the FUNCTION or DEF
// FN being emitted: its name, where one of the two may lack the type suffix.
func (g *CodeGenerator) isResultVar(id *ast.Identifier) bool {
	if g.funcRetVar == "" {
		return false
	}
	full := id.Name + id.TypeSuffix
	if strings.EqualFold(full, g.curFuncName) {
		return true
	}
	base := strings.TrimRight(g.curFuncName, "%&!#$")
	if !strings.EqualFold(id.Name, base) || (id.TypeSuffix != "" && base != g.curFuncName) {
		return false
	}
	for _, p := range g.procParams {
		if strings.EqualFold(p.Name, full) {
			return false
		}
	}
	// F$ in a numeric FUNCTION F is another variable.
	return id.TypeSuffix == "" || isStringType(full) == (g.funcRetType == "string")
}

// isSelfCall reports whether id, the name of the FUNCTION being emitted, calls it
// again. With parameters the name alone is always the result variable.
func (g *CodeGenerator) isSelfCall(id *ast.Identifier) bool {
	return g.callsSelf && !g.storing[id] && g.isResultVar(id)
}

// markStored notes the names that stmt stores into; see isSelfCall.
func (g *CodeGenerator) markStored(stmt ast.Statement) {
	if !g.callsSelf {
		return
	}
	targets := storeTargets(stmt)
	if s, ok := stmt.(*ast.FileInputStatement); ok && s.IsBinaryGet && len(targets) > 0 {
		targets = targets[1:] // the first one is the length in GET$
	}
	if g.storing == nil {
		g.storing = make(map[ast.Expression]bool)
	}
	for _, target := range targets {
		g.storing[target] = true
	}
}

// ---------------------------------------------------------------------------
// Binary expression
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitBinaryExpr(e *ast.BinaryExpr) string {
	op := strings.ToUpper(e.Operator)
	if goComparison(op) != "" {
		return "rt.BoolInt(" + g.emitComparison(e) + ")"
	}
	// Go calculates constants exactly: round as for variables.
	if v, ok := constFloat(e); ok && v-v == 0 && g.goTypeForExpr(e) == "float64" {
		s := strconv.FormatFloat(v, 'g', -1, 64)
		if !strings.ContainsAny(s, ".e") {
			s += ".0"
		}
		return "(" + s + ")"
	}
	left := g.operand(e.Left, g.emitExpr(e.Left))
	right := g.operand(e.Right, g.emitExpr(e.Right))

	switch op {
	case "+", "-", "*":
		if g.isIntArithmetic(e) {
			return g.emitIntArithmetic(e, left, right)
		}
		if v, ok := constFloat(e); !ok || fitsFloat("float32", v) { // Go rejects float32(-10) * 1E38, but not -10 * 1E38
			left, right = g.promoteNumericPair(e.Left, e.Right, left, right)
		}
		if t := g.goTypeForExpr(e); op == "*" && !onlyLiterals(e) {
			// The conversion keeps Go from calculating A * A - A * A with a fused
			// multiply-add, which rounds only one of the products.
			return fmt.Sprintf("%s(%s * %s)", t, left, right)
		}
		return fmt.Sprintf("(%s %s %s)", left, e.Operator, right)
	case "/":
		// Always a floating-point division, also for two integers.
		quotient := fmt.Sprintf("rt.Div(float64(%s), float64(%s))", left, right)
		if g.goTypeForExpr(e) == "float32" {
			return "float32(" + quotient + ")"
		}
		return quotient
	case "\\", "MOD":
		return g.emitDivMod(e, left, right)
	case "^":
		return fmt.Sprintf("rt.Pow(float64(%s), float64(%s))", left, right)
	case "AND":
		return fmt.Sprintf("(%s & %s)", g.bitOperand(e.Left, left), g.bitOperand(e.Right, right))
	case "OR":
		return fmt.Sprintf("(%s | %s)", g.bitOperand(e.Left, left), g.bitOperand(e.Right, right))
	case "XOR":
		return fmt.Sprintf("(%s ^ %s)", g.bitOperand(e.Left, left), g.bitOperand(e.Right, right))
	case "EQV":
		return fmt.Sprintf("(^(%s ^ %s))", g.bitOperand(e.Left, left), g.bitOperand(e.Right, right))
	case "IMP":
		return fmt.Sprintf("((^%s) | %s)", g.bitOperand(e.Left, left), g.bitOperand(e.Right, right))
	default:
		return fmt.Sprintf("(%s /* %s */ %s)", left, op, right)
	}
}

// goComparison returns the Go operator for a BASIC comparison operator, or ""
// for any other operator.
func goComparison(op string) string {
	switch op {
	case "=":
		return "=="
	case "<>", "><":
		return "!="
	case "<", ">", "<=", ">=":
		return op
	case "=<":
		return "<="
	case "=>":
		return ">="
	}
	return ""
}

// emitComparison returns the comparison e as a Go bool, for example (A > B).
func (g *CodeGenerator) emitComparison(e *ast.BinaryExpr) string {
	defer g.orderScope(e)()
	left, right := g.comparePair(e.Left, e.Right,
		g.operand(e.Left, g.emitExpr(e.Left)), g.operand(e.Right, g.emitExpr(e.Right)))
	return fmt.Sprintf("(%s %s %s)", left, goComparison(strings.ToUpper(e.Operator)), right)
}

// comparePair is promoteNumericPair for a comparison. Go calculates SQR(X) or I% / 3
// as float64. If BASIC has only SINGLE values here, both sides are rounded to SINGLE, so
// that Z = SQR(X) is true after the assignment Z = SQR(X).
func (g *CodeGenerator) comparePair(leftExpr, rightExpr ast.Expression, left, right string) (string, string) {
	lt, rt := g.goTypeForExpr(leftExpr), g.goTypeForExpr(rightExpr)
	tooBig := func(e ast.Expression) bool { // for a SINGLE
		v, ok := constFloat(e)
		return ok && !fitsFloat("float32", v)
	}
	if (lt == "float64" || rt == "float64" || tooBig(leftExpr) || tooBig(rightExpr)) && numericWidth(lt) >= 0 && numericWidth(rt) >= 0 &&
		!g.isDouble(leftExpr) && !g.isDouble(rightExpr) {
		return toSingle(leftExpr, left), toSingle(rightExpr, right)
	}
	return g.promoteNumericPair(leftExpr, rightExpr, left, right)
}

// toSingle rounds code, the value of e, to SINGLE without a check. Go rejects the
// conversion of a constant that is too large, such as 1E38 * 10.
func toSingle(e ast.Expression, code string) string {
	if v, ok := constFloat(e); onlyLiterals(e) && !(ok && fitsFloat("float32", v)) {
		return "rt.Single(float64(" + code + "))"
	}
	return "float32(" + code + ")"
}

// onlyLiterals reports whether e is built from number literals alone, so that
// its Go form can be a constant expression.
func onlyLiterals(e ast.Expression) bool {
	switch e := e.(type) {
	case *ast.NumberLiteral:
		return true
	case *ast.GroupExpr:
		return onlyLiterals(e.Inner)
	case *ast.UnaryExpr:
		return onlyLiterals(e.Operand)
	case *ast.BinaryExpr:
		return onlyLiterals(e.Left) && onlyLiterals(e.Right)
	}
	return false
}

// promoteNumericPair inspects the Go types of left and right AST expressions
// and, when they differ and both are numeric, wraps the narrower one in an
// explicit cast to the wider type.  This prevents Go "mismatched types" errors
// such as "invalid operation: float32 + float64".
//
// String operands (concatenation with +) are left untouched.
// Untyped numeric literals (NumberLiteral without a suffix) are also left
// untouched because Go untyped constants convert automatically at the use site.
func (g *CodeGenerator) promoteNumericPair(
	leftExpr, rightExpr ast.Expression,
	leftStr, rightStr string,
) (string, string) {
	lt := g.goTypeForExpr(leftExpr)
	rt := g.goTypeForExpr(rightExpr)

	// If either side is string, skip — string concatenation needs no cast.
	if lt == "string" || rt == "string" {
		return leftStr, rightStr
	}

	// If types are the same, nothing to do.
	if lt == rt {
		return leftStr, rightStr
	}

	// Untyped NumberLiterals (NumType == NumSingle by default when no suffix)
	// emit as plain untyped Go constants; Go coerces them automatically.
	// We still need to handle the case where one side IS typed (identifier)
	// and the other IS an untyped literal — the literal will coerce fine on
	// its own, but when both are typed and different we must cast.
	_, leftIsLiteral := leftExpr.(*ast.NumberLiteral)
	_, rightIsLiteral := rightExpr.(*ast.NumberLiteral)

	lw := numericWidth(lt)
	rw := numericWidth(rt)

	if lw < 0 || rw < 0 {
		// Non-standard types — leave unchanged.
		return leftStr, rightStr
	}

	wider := g.widerType(leftExpr, rightExpr, lt, rt)
	if lt != wider {
		// left is narrower — cast it unless it's an untyped literal
		if !leftIsLiteral {
			leftStr = fmt.Sprintf("%s(%s)", wider, leftStr)
		}
	}
	if rt != wider {
		// right is narrower — cast it unless it's an untyped literal
		if !rightIsLiteral {
			rightStr = fmt.Sprintf("%s(%s)", wider, rightStr)
		}
	}

	return leftStr, rightStr
}

// ---------------------------------------------------------------------------
// Unary expression
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitUnaryExpr(e *ast.UnaryExpr) string {
	operand := g.operand(e.Operand, g.emitExpr(e.Operand))
	op := strings.ToUpper(e.Operator)

	switch op {
	case "-":
		if isIntType(g.goTypeForExpr(e.Operand)) && !onlyLiterals(e) {
			operand = intOperand(e.Operand, operand)
		}
		if strings.HasPrefix(operand, "-") { // -&HFFFF; Go reads -- as one token
			operand = "(" + operand + ")"
		}
		return fmt.Sprintf("(-%s)", operand)
	case "+":
		return fmt.Sprintf("(+%s)", operand)
	case "NOT":
		return fmt.Sprintf("(^%s)", g.bitOperand(e.Operand, operand))
	default:
		return fmt.Sprintf("(%s%s)", e.Operator, operand)
	}
}

// ---------------------------------------------------------------------------
// Function call — mapping BASIC built-ins to the runtime package
//
// BASIC has a large library of built-in functions (ABS, SIN, LEFT$, etc.)
// that must be available in every program.  In a native-code compiler these
// would be part of the language runtime linked directly into the binary.  In
// this transpiler they live in the separate runtime package (aliased "rt"),
// which is unconditionally imported into every generated file.
//
// The dispatch strategy is a large switch on the upper-cased function name.
// Each known built-in case emits the corresponding "rt.FuncName(…)" call,
// performing any necessary argument coercions (e.g., int() casts for
// functions that require integer arguments in Go even though BASIC treats
// all numbers as float64).
//
// Several built-ins return two values (result, error) in the runtime package.
// rt.Must turns them into an expression and raises the BASIC error.
//
// The "default" case handles user-defined SUB/FUNCTION calls: the name is
// mangled and called directly, since user functions end up as top-level Go
// functions in the same package.
//
// TUTORIAL — Built-in functions and the runtime library
//
// Every language has a standard library of built-in functions. In BASIC, these
// are part of the language itself — SIN, LEFT$, CHR$, etc. are keywords, not
// library calls. In the generated Go, there is no such built-in support, so
// we need a bridge.
//
// The bridge is the runtime package. It is a purpose-built Go library
// that implements all BASIC built-ins as regular Go functions. This approach is
// called a "runtime library" pattern and is used by virtually all compilers and
// transpilers:
//   - C has libc (printf, malloc, strcpy, ...)
//   - Java has java.lang (Math, String, ...)
//   - This transpiler has runtime (rt.Sin, rt.Left, rt.Chr, ...)
//
// The emitFunctionCall switch is the mapping table between the BASIC built-in
// name and its runtime equivalent. For functions where the mapping is trivial
// (same semantics, different name), the case is one line:
//
//   case "SIN": return fmt.Sprintf("rt.Sin(%s)", castF64(0))
//
// For functions that can fail, rt.Must bridges the gap between Go's (value,
// error) results and an expression:
//
//   case "SQR": return fmt.Sprintf("rt.Must(rt.Sqr(%s))", castF64(0))
//
// TUTORIAL — The castF64 helper and Go's strict typing
//
// BASIC treats all numeric arguments to built-in functions as float64 (or at
// least automatically converts them). Go does not: passing a float32 where
// float64 is expected is a compile error.
//
// The castF64 helper wraps an argument in float64(...) when its inferred type
// is not already float64. This is a common pattern in transpilers from weakly-
// typed to strongly-typed languages: insert explicit coercions wherever the
// source language would have performed an implicit conversion.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitFunctionCall(fc *ast.FunctionCall) string {
	name := strings.ToUpper(fc.Name)
	if isBoundsFunc(name) {
		return g.emitBoundsCall(fc)
	}
	args := make([]string, 0, len(fc.Args))
	isUser := g.isFuncName(fc.Name)
	for _, a := range fc.Args {
		s := g.emitExpr(a)
		if !isUser { // else see coerceCallArgs
			s = g.operand(a, s)
		}
		args = append(args, s)
	}

	// castF64 wraps the emitted string for fc.Args[i] in float64(...) when the
	// inferred Go type of that argument is not already float64.  This ensures
	// that passing a float32 or int16 variable to a runtime function that
	// accepts float64 does not cause a Go compilation error.
	castF64 := func(i int) string {
		s := g.argN(args, i)
		if i < len(fc.Args) && g.goTypeForExpr(fc.Args[i]) == "float64" {
			return s
		}
		return "float64(" + s + ")"
	}

	// count returns argument i as a Go int, rounded.
	count := func(i int) string {
		if i >= len(fc.Args) {
			return "int(0)"
		}
		return g.bitOperand(fc.Args[i], args[i])
	}

	switch name {
	// Math functions.
	case "ABS":
		return fmt.Sprintf("rt.Abs(%s)", castF64(0))
	case "SGN":
		return fmt.Sprintf("rt.Sgn(%s)", castF64(0))
	case "INT":
		return fmt.Sprintf("rt.IntFloor(%s)", castF64(0))
	case "FIX":
		return fmt.Sprintf("rt.Fix(%s)", castF64(0))
	case "CEIL":
		return fmt.Sprintf("rt.Ceil(%s)", castF64(0))
	case "SQR":
		return fmt.Sprintf("rt.Must(rt.Sqr(%s))", castF64(0))
	case "EXP":
		return fmt.Sprintf("rt.Exp(%s)", castF64(0))
	case "EXP2":
		return fmt.Sprintf("rt.Exp2(%s)", castF64(0))
	case "EXP10":
		return fmt.Sprintf("rt.Exp10(%s)", castF64(0))
	case "LOG":
		return fmt.Sprintf("rt.Must(rt.Log(%s))", castF64(0))
	case "LOG2":
		return fmt.Sprintf("rt.Must(rt.Log2(%s))", castF64(0))
	case "LOG10":
		return fmt.Sprintf("rt.Must(rt.Log10(%s))", castF64(0))
	case "SIN":
		return fmt.Sprintf("rt.Sin(%s)", castF64(0))
	case "COS":
		return fmt.Sprintf("rt.Cos(%s)", castF64(0))
	case "TAN":
		return fmt.Sprintf("rt.Tan(%s)", castF64(0))
	case "ATN":
		return fmt.Sprintf("rt.Atn(%s)", castF64(0))

	// Conversion functions.
	case "CINT":
		return fmt.Sprintf("rt.Must(rt.Cint(%s))", castF64(0))
	case "CLNG":
		return fmt.Sprintf("rt.Must(rt.Clng(%s))", castF64(0))
	case "CSNG":
		return fmt.Sprintf("rt.Csng(%s)", castF64(0))
	case "CDBL":
		return fmt.Sprintf("rt.Cdbl(%s)", castF64(0))

	// String functions.
	case "LEFT$":
		return fmt.Sprintf("rt.Left(%s, %s)", g.argN(args, 0), count(1))
	case "RIGHT$":
		return fmt.Sprintf("rt.Right(%s, %s)", g.argN(args, 0), count(1))
	case "MID$":
		if len(args) >= 3 {
			return fmt.Sprintf("rt.Mid(%s, %s, %s)", args[0], count(1), count(2))
		}
		return fmt.Sprintf("rt.Mid(%s, %s, rt.ToEnd)", g.argN(args, 0), count(1))
	case "LEN":
		if len(fc.Args) == 1 {
			if rec := g.recordType(fc.Args[0]); rec != nil {
				return "int(" + g.recordSize(fc.Pos(), rec.Name, 0) + ")"
			}
			if w := numericWidth(g.goTypeForExpr(fc.Args[0])); w >= 0 {
				return []string{"int(2)", "int(4)", "int(4)", "int(8)"}[w]
			}
		}
		return fmt.Sprintf("rt.Len(%s)", g.oneArg(args))
	case "INSTR":
		if len(args) >= 3 {
			return fmt.Sprintf("rt.Instr(%s, %s, %s)", count(0), args[1], args[2])
		}
		return fmt.Sprintf("rt.Instr(1, %s, %s)", g.argN(args, 0), g.argN(args, 1))
	case "ASC":
		return fmt.Sprintf("rt.Must(rt.Asc(%s))", g.oneArg(args))
	case "CHR$":
		return fmt.Sprintf("rt.Must(rt.Chr(%s))", count(0))
	case "STR$":
		if len(fc.Args) == 0 {
			return "rt.Str(0)"
		}
		return fmt.Sprintf("rt.Str(%s)", g.emitPrintable(fc.Args[0]))
	case "VAL":
		return fmt.Sprintf("rt.Val(%s)", g.oneArg(args))
	case "HEX$":
		return fmt.Sprintf("rt.Hex(%s)", count(0))
	case "OCT$":
		return fmt.Sprintf("rt.Oct(%s)", count(0))
	case "BIN$":
		return fmt.Sprintf("rt.Bin(%s)", count(0))
	case "UCASE$":
		return fmt.Sprintf("rt.UCase(%s)", g.oneArg(args))
	case "LCASE$":
		return fmt.Sprintf("rt.LCase(%s)", g.oneArg(args))
	case "LTRIM$":
		return fmt.Sprintf("rt.LTrim(%s)", g.oneArg(args))
	case "RTRIM$":
		return fmt.Sprintf("rt.RTrim(%s)", g.oneArg(args))
	case "TRIM$":
		return fmt.Sprintf("rt.Trim(%s)", g.oneArg(args))
	case "SPACE$":
		return fmt.Sprintf("rt.Space(%s)", count(0))
	case "STRING$":
		// Second arg: can be char code (numeric) or a string (use first byte).
		// byte(string) is invalid in Go; rt.FirstByte also accepts an empty string.
		if len(fc.Args) >= 2 && g.isStringExpr(fc.Args[1]) {
			return fmt.Sprintf("rt.StringRepeat(%s, rt.FirstByte(%s))", count(0), g.argN(args, 1))
		}
		return fmt.Sprintf("rt.StringRepeat(%s, rt.CharByte(%s))", count(0), castF64(1))

	// Conversion binary functions.
	case "MKI$":
		if len(args) == 0 {
			return "rt.Mki(0)"
		}
		return fmt.Sprintf("rt.Mki(%s)", g.convertTo("int16", args[0], fc.Args[0]))
	case "MKL$":
		if len(args) == 0 {
			return "rt.Mkl(0)"
		}
		return fmt.Sprintf("rt.Mkl(%s)", g.convertTo("int32", args[0], fc.Args[0]))
	case "MKS$":
		if len(args) == 0 {
			return "rt.Mks(0)"
		}
		return fmt.Sprintf("rt.Mks(%s)", g.convertTo("float32", args[0], fc.Args[0]))
	case "MKD$":
		return fmt.Sprintf("rt.Mkd(%s)", castF64(0))
	case "CVI":
		return fmt.Sprintf("rt.Must(rt.Cvi(%s))", g.oneArg(args))
	case "CVL":
		return fmt.Sprintf("rt.Must(rt.Cvl(%s))", g.oneArg(args))
	case "CVS":
		return fmt.Sprintf("rt.Must(rt.Cvs(%s))", g.oneArg(args))
	case "CVD":
		return fmt.Sprintf("rt.Must(rt.Cvd(%s))", g.oneArg(args))

	// Random. rng.Rnd returns float64 but BASIC's default numeric type is float32,
	// so wrap in float32() to avoid mismatched-type errors when mixed with
	// float32 operands like (High - Low + 1).
	case "RND":
		g.needRng = true
		if len(args) > 0 {
			return fmt.Sprintf("float32(rng.Rnd(%s))", castF64(0))
		}
		return "float32(rng.Rnd(1))"

	// Timer / system.
	case "TIMER":
		return "rt.Timer()"
	case "DATE$":
		return "rt.DateStr()"
	case "TIME$":
		return "rt.TimeStr()"
	case "COMMAND$":
		return "rt.CommandStr()"
	case "ENVIRON$":
		return fmt.Sprintf("rt.EnvironGet(%s)", g.oneArg(args))

	// Keyboard, cursor and USING after other PRINT items.
	case "INPUT$":
		if len(args) >= 2 {
			g.needFileManager = true
			return fmt.Sprintf("rt.Must(fm.FileInputChars(%s, %s))", count(0), count(1))
		}
		return fmt.Sprintf("rt.Must(rt.InputChars(%s))", count(0))
	case "POS":
		return "rt.Out.Pos()"
	case ast.UsingFunc:
		for i := 1; i < len(args); i++ {
			args[i] = g.checkedValue(fc.Args[i], args[i])
		}
		return fmt.Sprintf("rt.PrintUsing(%s, []interface{}{%s})", g.argN(args, 0), strings.Join(args[1:], ", "))

	// TAB / SPC.
	case "TAB":
		return fmt.Sprintf("rt.Spc(%s)", count(0))
	case "SPC":
		return fmt.Sprintf("rt.Spc(%s)", count(0))

	// Graphics functions.
	case "POINT":
		if len(args) >= 2 {
			return fmt.Sprintf("rt.Point(%s, %s)", castF64(0), castF64(1))
		}
		return fmt.Sprintf("rt.PointInfo(%s)", count(0))
	case "PMAP":
		return fmt.Sprintf("rt.Pmap(%s, %s)", castF64(0), count(1))

	// Memory / hardware stubs.
	case "FRE":
		if len(args) > 0 {
			// FRE of a string selects the string memory pool in BASIC. rt.Fre
			// ignores its argument, and float64(string) is invalid Go.
			if g.isStringExpr(fc.Args[0]) {
				return "rt.Fre(0.0)"
			}
			return fmt.Sprintf("rt.Fre(%s)", castF64(0))
		}
		return "rt.Fre(0)"
	case "PEN", "STICK", "STRIG":
		return "rt.NoDevice(" + castF64(0) + ")"
	case "PEEK":
		if len(args) > 0 {
			return fmt.Sprintf("rt.Peek(%s)", castF64(0))
		}
		return "rt.Peek(0)"

	// File functions.
	case "LOF", "LOC", "SEEK":
		g.needFileManager = true
		method := map[string]string{"LOF": "Lof", "LOC": "Loc", "SEEK": "FileSeekPos"}[name]
		return fmt.Sprintf("float64(rt.Must(fm.%s(%s)))", method, count(0))
	case "EOF":
		// EOF(filenum) returns -1 (true) or 0 (false) in BASIC.
		if len(args) > 0 {
			g.needFileManager = true
			return fmt.Sprintf("func() float64 { if rt.Must(fm.Eof(%s)) { return -1 }; return 0 }()", count(0))
		}
		return "float64(0) /* EOF: no file number */"

	default:
		// User-defined function or unmapped built-in: call directly.
		// Coerce arguments to match parameter types when available.
		if declared, _ := g.function(fc.Name); declared != "" && declared != fc.Name {
			fc = &ast.FunctionCall{BasePos: fc.BasePos, Name: declared, Args: fc.Args}
		}
		mangledName := mangleName(fc.Name)
		if g.program != nil && g.subFuncNames[strings.ToUpper(fc.Name)] {
			coerced, copies := g.coerceCallArgs(fc, args)
			return g.wrapCall(fc.Name, coerced, copies)
		}
		return fmt.Sprintf("%s(%s)", mangledName, strings.Join(args, ", "))
	}
}

// ---------------------------------------------------------------------------
// Array access — BASIC bounds vs. Go 0-based slices
//
// "DIM A(10)" declares the elements A(0) through A(10), so the slice has one
// element more than the upper bound, and the subscript is the Go index:
//
//	DIM A(10)       →  A = make([]float32, int(10)+1)     A(I)  →  A[int(I)]
//
// With another lower bound, from DIM A(2 TO 5) or OPTION BASE 1, the slice starts
// at that bound, which is subtracted from each subscript:
//
//	DIM A(2 TO 5)   →  A = make([]float32, int(5)+1-2)    A(I)  →  A[int(I)-2]
//
// indexCode and dimIndex in bounds.go write the index.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitArrayAccess(aa *ast.ArrayAccess) string {
	// Check if this name resolves to a user-defined FUNCTION or SUB in the
	// symbol table.  The parser cannot always distinguish a function call from
	// an array access when there are no parenthesised DECLARE or DIM hints,
	// so it may produce an ArrayAccess node for what is really a call site.
	// Here we do a symbol-table lookup and, when the name is a function/sub,
	// emit a proper Go function call instead of a slice index expression.
	fullName := aa.Name + aa.TypeSuffix
	isFunc := g.isFuncName(fullName)
	if g.table != nil && !isFunc {
		sym := g.table.Lookup(fullName)
		isFunc = sym != nil && (sym.Type == semantic.SymFunction || sym.Type == semantic.SymSub || sym.Type == semantic.SymDefFn)
	}
	if isFunc {
		if declared, _ := g.function(fullName); declared != "" {
			fullName = declared
		}
		args := make([]string, 0, len(aa.Indices))
		for _, idx := range aa.Indices {
			args = append(args, g.emitExpr(idx))
		}
		// Coerce arguments to match parameter types.
		fc := &ast.FunctionCall{Name: fullName, Args: aa.Indices}
		coerced, copies := g.coerceCallArgs(fc, args)
		return g.wrapCall(fullName, coerced, copies)
	}

	name := g.useArray(aa.Name+aa.TypeSuffix, len(aa.Indices))
	if len(aa.Indices) == 0 {
		// No indices — array passed by reference (e.g., as a SUB parameter)
		return g.arrayRef(name)
	}
	return g.arrayRef(name) + g.indexCode(name, aa.Indices)
}

// ---------------------------------------------------------------------------
// Helper: convert an expression to a Go bool expression
// ---------------------------------------------------------------------------

// toBoolExprFromNode returns e as a Go condition. A comparison is used as it
// is; any other expression is a number, which is true when it is not 0. This
// is the only way to turn a BASIC expression into a Go condition.
func (g *CodeGenerator) toBoolExprFromNode(e ast.Expression) string {
	switch e := e.(type) {
	case *ast.GroupExpr:
		return g.toBoolExprFromNode(e.Inner)
	case *ast.BinaryExpr:
		if goComparison(strings.ToUpper(e.Operator)) != "" {
			return g.emitComparison(e)
		}
	}
	return "(" + g.emitExpr(e) + ") != 0"
}

// ---------------------------------------------------------------------------
// Label name mapping
// ---------------------------------------------------------------------------

func (g *CodeGenerator) labelName(target string) string {
	// If the target looks numeric, use line_NNN.
	if _, err := strconv.Atoi(target); err == nil {
		return "line_" + target
	}
	// Otherwise use label_NAME (sanitized).
	return "label_" + sanitizeGoIdent(target)
}

// ---------------------------------------------------------------------------
// Argument helpers
// ---------------------------------------------------------------------------

func (g *CodeGenerator) oneArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return "0"
}

// coerceCallArgs wraps each argument in a type cast if the Go type of the
// argument differs from the declared parameter type of the called function.
// For by-ref parameters (see byref.go), it wraps the argument in &, creating a
// temp variable for literals that can't be addressed directly. The copies are
// for wrapCall.
func (g *CodeGenerator) coerceCallArgs(fc *ast.FunctionCall, args []string) (result []string, copies []refCopy) {
	// Find the function/sub declaration in the program.
	var params []ast.Parameter
	upperName := strings.ToUpper(fc.Name)
	for _, stmt := range g.procedures() {
		switch s := stmt.(type) {
		case *ast.FunctionDeclaration:
			if strings.ToUpper(s.Name) == upperName && !s.IsForward {
				params = s.Params
			}
		case *ast.SubDeclaration:
			if strings.ToUpper(s.Name) == upperName && !s.IsForward {
				params = s.Params
			}
		case *ast.DefFnDeclaration:
			if strings.ToUpper(s.Name) == upperName {
				params = s.Params // by value: not in g.byRef
			}
		}
	}
	if params == nil {
		return args, nil
	}
	byRef := g.byRef[upperName]

	result = make([]string, len(args))
	copy(result, args)
	for i := 0; i < len(result) && i < len(params); i++ {
		if params[i].IsArray {
			if i < len(fc.Args) {
				if id, ok := fc.Args[i].(*ast.Identifier); ok { // A instead of A()
					result[i] = g.arrayRef(g.arrayName(id.Name + id.TypeSuffix))
				}
				if name := wholeArray(fc.Args[i]); name != "" {
					g.checkArrayArg(fc.Args[i], name, params[i])
					if length := g.fixedLength(fc.Args[i]); length != nil {
						copies = append(copies, refCopy{index: i, arg: g.arrayRef(g.arrayName(name)), array: true, fix: g.intExpr(length)})
					}
					lower := g.lowerArg(g.arrayName(name))
					if g.isArrayRef(&params[i]) {
						result[i], lower = "&"+result[i], strings.Replace(lower, ", ", ", &", 1)
					}
					result[i] += lower
				}
			}
			continue // array params don't need scalar casts
		}
		paramType := g.goTypeForParamType(params[i].Type, params[i].Name)
		mangledParam := mangleName(params[i].Name)
		if i < len(fc.Args) {
			g.isRecordCopy(fc.Args[i].Pos(), paramType, fc.Args[i]) // reports a type mismatch
		}

		if byRef[mangledParam] {
			// By-ref parameter: need to pass &arg.
			argType := ""
			if i < len(fc.Args) && g.isVariable(fc.Args[i]) {
				argType = g.goTypeForExpr(fc.Args[i])
			}
			if id, ok := fc.Args[i].(*ast.Identifier); ok && argType == paramType && g.paramsByRef[mangleName(id.Name+id.TypeSuffix)] && !g.isResultVar(id) {
				result[i] = mangleName(id.Name + id.TypeSuffix) // already a pointer
			} else if length := g.fixedLength(fc.Args[i]); argType == paramType && length != nil {
				c := refCopy{index: i, arg: result[i], argType: argType, param: paramType, fix: g.intExpr(length)}
				copies, result[i] = addCopy(copies, c, fc.Args[i])
			} else if argType == paramType {
				result[i] = fmt.Sprintf("&%s", result[i])
			} else if numericWidth(argType) >= 0 && numericWidth(paramType) >= 0 {
				c := refCopy{index: i, arg: result[i], argType: argType, param: paramType}
				copies, result[i] = addCopy(copies, c, fc.Args[i])
			} else {
				// Non-addressable (literal, expression, function call, etc.):
				// use inline func to create a temp addressable value.
				if paramType == "string" {
					result[i] = fmt.Sprintf("func() *%s { v_ := %s; return &v_ }()", paramType, result[i])
				} else {
					if i < len(fc.Args) {
						result[i] = g.convertTo(paramType, result[i], fc.Args[i])
					}
					result[i] = fmt.Sprintf("func() *%s { v_ := %s; return &v_ }()", paramType, result[i])
				}
			}
			continue
		}

		if _, value := fc.Args[min(i, len(fc.Args)-1)].(*ast.GroupExpr); value || byRef == nil || params[i].IsByVal {
			// Another parameter stands for the variable itself.
			result[i] = g.operand(fc.Args[i], result[i])
		}
		pw := numericWidth(paramType)
		if pw < 0 {
			continue // non-numeric parameter
		}
		// Check if the argument is a plain untyped literal — if so, skip
		// (Go handles untyped constant conversion automatically).
		if i < len(fc.Args) {
			_, isLit := fc.Args[i].(*ast.NumberLiteral)
			if conv := g.convertTo(paramType, result[i], fc.Args[i]); !isLit || strings.HasPrefix(conv, "rt.") {
				result[i] = conv
			}
			continue
		}
		// Always wrap the argument in a type cast to the parameter type.
		// This handles cases where goTypeForExpr is inaccurate due to
		// untyped constant inference by Go.
		result[i] = fmt.Sprintf("%s(%s)", paramType, result[i])
	}
	return result, copies
}

func (g *CodeGenerator) argN(args []string, n int) string {
	if n < len(args) {
		return args[n]
	}
	return "0"
}
