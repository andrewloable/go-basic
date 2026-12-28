package codegen

import (
	"fmt"
	"math"
	"math/bits"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Integer conversion and arithmetic
//
// A Go conversion such as int16(x) truncates a fraction and drops high bits.
// BASIC rounds to the nearest integer (half to even) and raises "Overflow", so
// a value goes through rt.ToInt16 or rt.ToInt32 when it is stored in an INTEGER
// or LONG; for whole numbers these are rt.IntToInt16 and rt.IntToInt32. Until then +, - and * of integers are calculated as a Go int.
// ---------------------------------------------------------------------------

// isIntType reports whether the Go type is an integer type.
func isIntType(goT string) bool {
	return goT == "int16" || goT == "int32" || goT == "int"
}

// stripGroup removes the parentheses around e.
func stripGroup(e ast.Expression) ast.Expression {
	for {
		group, ok := e.(*ast.GroupExpr)
		if !ok {
			return e
		}
		e = group.Inner
	}
}

// intLiteral returns the value of a whole number literal with an optional sign.
func intLiteral(e ast.Expression) (int64, bool) {
	switch e := stripGroup(e).(type) {
	case *ast.NumberLiteral:
		if e.Value == math.Trunc(e.Value) && math.Abs(e.Value) < 1<<53 {
			return int64(e.Value), true
		}
	case *ast.UnaryExpr:
		v, ok := intLiteral(e.Operand)
		switch e.Operator {
		case "-":
			return -v, ok
		case "+":
			return v, ok
		}
	}
	return 0, false
}

// convertTo returns the Go code v of the BASIC expression value, converted to
// the type goT of the variable that receives it.
func (g *CodeGenerator) convertTo(goT, v string, value ast.Expression) string {
	if numericWidth(goT) < 0 {
		return v // a string or a record
	}
	plain := fmt.Sprintf("%s(%s)", goT, v)
	if goT != "int16" && goT != "int32" {
		if !g.canOverflow(goT, value) {
			return plain
		}
		return checkedFloat(goT, v, value)
	}
	if n, ok := intLiteral(value); ok {
		if goT == "int16" && n == int64(int16(n)) || goT == "int32" && n == int64(int32(n)) {
			return plain
		}
	}
	name := ""
	switch e := value.(type) {
	case *ast.Identifier:
		name = e.Name + e.TypeSuffix
	case *ast.ArrayAccess:
		name = e.Name + e.TypeSuffix
	}
	if name != "" && !g.isFuncName(name) && !isBuiltinIdent(strings.ToUpper(name)) && g.goTypeForExpr(value) == goT {
		return plain
	}
	if isIntType(g.goTypeForExpr(value)) && !onlyLiterals(value) { // Go rejects a constant that does not fit
		if bits := g.intBits(value); bits < 15 || bits < 31 && goT == "int32" {
			return plain
		}
		return fmt.Sprintf("rt.IntToI%s(%s)", goT[1:], intOperand(value, v))
	}
	if goT == "int16" {
		return fmt.Sprintf("rt.ToInt16(float64(%s))", v)
	}
	return fmt.Sprintf("rt.ToInt32(float64(%s))", v)
}

// floatName maps the Go types of SINGLE and DOUBLE to the end of the names of
// runtime functions.
var floatName = map[string]string{"float32": "Single", "float64": "Double"}

// checkedFloat returns the Go code v of the BASIC expression value, converted to
// float32 or float64, with a check for "Overflow".
func checkedFloat(goT, v string, value ast.Expression) string {
	if _, constant := constFloat(value); constant { // Go rejects a constant that does not fit
		return goT + "(rt.Overflow())"
	}
	return "rt.To" + floatName[goT] + "(" + v + ")"
}

// constFloat returns the value of an expression that is a constant in Go too.
func constFloat(e ast.Expression) (float64, bool) {
	if e == nil || !onlyLiterals(e) {
		return 0, false
	}
	switch e := stripGroup(e).(type) {
	case *ast.NumberLiteral:
		return e.Value, true
	case *ast.UnaryExpr:
		v, ok := constFloat(e.Operand)
		switch e.Operator {
		case "-":
			return -v, ok
		case "+":
			return v, ok
		}
	case *ast.BinaryExpr:
		l, okL := constFloat(e.Left)
		r, okR := constFloat(e.Right)
		switch e.Operator {
		case "+":
			return l + r, okL && okR
		case "-":
			return l - r, okL && okR
		case "*":
			return l * r, okL && okR
		}
	}
	return 0, false
}

// fitsFloat reports whether the Go type goT, float32 or float64, can hold v.
func fitsFloat(goT string, v float64) bool {
	if goT == "float32" {
		v = float64(float32(v))
	}
	return v-v == 0
}

// canOverflow reports whether the value of the BASIC expression e may be too
// large for goT, float32 or float64. Variables and the results of procedures were
// checked when they were stored. e can be nil: an unknown value.
func (g *CodeGenerator) canOverflow(goT string, e ast.Expression) bool {
	if e == nil {
		return true
	}
	if v, ok := constFloat(e); ok {
		return !fitsFloat(goT, v)
	}
	e = stripGroup(e)
	t := g.goTypeForExpr(e)
	if isIntType(t) {
		return false
	}
	bin, _ := e.(*ast.BinaryExpr)
	if bin != nil && bin.Operator == "/" && isIntType(g.goTypeForExpr(bin.Left)) && isIntType(g.goTypeForExpr(bin.Right)) {
		return false
	}
	if numericWidth(t) > numericWidth(goT) {
		return true
	}
	switch e := e.(type) {
	case *ast.UnaryExpr:
		return g.canOverflow(goT, e.Operand)
	case *ast.BinaryExpr:
		// An integer is too small to change the largest SINGLE.
		if e.Operator == "+" || e.Operator == "-" {
			return !(g.isSmall(e.Left) && !g.canOverflow(goT, e.Right) || g.isSmall(e.Right) && !g.canOverflow(goT, e.Left))
		}
		return true
	case *ast.FunctionCall:
		return !g.isFuncName(e.Name) && !strings.EqualFold(e.Name, "RND")
	}
	return false
}

// isSmall reports whether e is an integer or a constant of that size.
func (g *CodeGenerator) isSmall(e ast.Expression) bool {
	if v, ok := constFloat(e); ok {
		return math.Abs(v) < 1<<62
	}
	return isIntType(g.goTypeForExpr(e))
}

// checkedValue returns the Go code v of the BASIC expression e, with a check for
// "Overflow" if it is a floating-point value that needs one.
func (g *CodeGenerator) checkedValue(e ast.Expression, v string) string {
	if goT := g.goTypeForExpr(e); floatName[goT] != "" && g.canOverflow(goT, e) {
		return checkedFloat(goT, v, e)
	}
	return v
}

// isIntArithmetic reports whether e is + - * of two integers.
func (g *CodeGenerator) isIntArithmetic(e *ast.BinaryExpr) bool {
	switch e.Operator {
	case "+", "-", "*":
		return isIntType(g.goTypeForExpr(e.Left)) && isIntType(g.goTypeForExpr(e.Right))
	}
	return false
}

// maxIntBits is the largest result of intBits that fits in a Go int.
const maxIntBits = 62

// intBits returns a number n so that the integer expression e is never outside
// -2^n to 2^n.
func (g *CodeGenerator) intBits(e ast.Expression) int {
	e = stripGroup(e)
	if v, ok := intLiteral(e); ok {
		return bits.Len64(uint64(max(v, -v, 1) - 1))
	}
	switch e := e.(type) {
	case *ast.UnaryExpr:
		return max(g.intBits(e.Operand), 31)
	case *ast.BinaryExpr:
		if goComparison(e.Operator) != "" {
			return 0
		}
		l, r := g.intBits(e.Left), g.intBits(e.Right)
		switch strings.ToUpper(e.Operator) {
		case "+", "-":
			return max(l, r) + 1
		case "*":
			return l + r
		case "\\": // the operands are LONG numbers
			if n, ok := intLiteral(e.Right); ok && max(n, -n) >= 2 {
				return min(l, 31) - 1
			}
		case "MOD":
			if n, ok := intLiteral(e.Right); ok && n != 0 && r <= 31 {
				return r
			}
		}
		return max(l, r, 31)
	}
	if g.goTypeForExpr(e) == "int16" {
		return 15
	}
	return 31
}

// intOperand returns the operand s of integer arithmetic as a Go int.
func intOperand(e ast.Expression, s string) string {
	switch stripGroup(e).(type) {
	case *ast.NumberLiteral, *ast.BinaryExpr:
		return s // an untyped constant or an int
	}
	return "int(" + s + ")"
}

// emitIntArithmetic returns + - * of two integers. A result that may not fit in
// a Go int is calculated as a DOUBLE; goTypeForExpr uses the same rule.
func (g *CodeGenerator) emitIntArithmetic(e *ast.BinaryExpr, left, right string) string {
	if _, constant := constFloat(e); constant {
		return fmt.Sprintf("(%s %s %s)", left, e.Operator, right)
	}
	if g.intBits(e) > maxIntBits {
		return fmt.Sprintf("float64(float64(%s) %s float64(%s))", left, e.Operator, right)
	}
	return fmt.Sprintf("(%s %s %s)", intOperand(e.Left, left), e.Operator, intOperand(e.Right, right))
}

// longOperand returns the operand s of \ and MOD, which is a whole number in Go,
// as a Go int with a check for the range of a LONG.
func (g *CodeGenerator) longOperand(e ast.Expression, s string) string {
	s = intOperand(e, s)
	n, literal := intLiteral(e)
	if literal && n == int64(int32(n)) || !literal && (g.intBits(e) < 31 || g.goTypeForExpr(e) == "int32") {
		return s
	}
	return "int(rt.IntToInt32(" + s + "))"
}

// isWhole reports whether the Go code of e is an integer or a whole constant.
func (g *CodeGenerator) isWhole(e ast.Expression) bool {
	_, whole := intLiteral(e)
	return whole || isIntType(g.goTypeForExpr(e)) && !onlyLiterals(e)
}

// emitDivMod returns \ or MOD. Both operands are rounded to a LONG first.
func (g *CodeGenerator) emitDivMod(e *ast.BinaryExpr, left, right string) string {
	name, op := "Div", "/"
	if e.Operator != "\\" {
		name, op = "Mod", "%"
	}
	if onlyLiterals(e) || !g.isWhole(e.Left) || !g.isWhole(e.Right) {
		if name == "Div" {
			name = "IDiv"
		}
		return fmt.Sprintf("rt.%s(float64(%s), float64(%s))", name, left, right)
	}
	left, right = g.longOperand(e.Left, left), g.longOperand(e.Right, right)
	if n, ok := intLiteral(e.Right); ok && n != 0 {
		return fmt.Sprintf("(%s %s %s)", left, op, right)
	}
	return fmt.Sprintf("rt.Int%s(%s, %s)", name, left, right)
}

// bitOperand returns the operand s of AND, OR, XOR, EQV, IMP or NOT as a Go
// int. A fraction is rounded.
func (g *CodeGenerator) bitOperand(e ast.Expression, s string) string {
	return "int(" + g.wholeNumber(e, s) + ")"
}

// intExpr returns the BASIC expression e as a Go int, rounded.
func (g *CodeGenerator) intExpr(e ast.Expression) string {
	if e, ok := e.(*goExpression); ok {
		return e.code
	}
	return g.bitOperand(e, g.value(e))
}

// notNegative is intExpr for an argument whose value -1 would mean "left out" in
// the runtime: a negative number is error 5.
func (g *CodeGenerator) notNegative(e ast.Expression) string {
	if n, ok := intLiteral(e); ok && n >= 0 {
		return g.intExpr(e)
	}
	return "rt.NotNegative(" + g.intExpr(e) + ")"
}

// wholeNumber returns the numeric expression e, whose Go code is s, for use in
// int(). A fraction is rounded. A number outside of the range of a LONG is error 6.
func (g *CodeGenerator) wholeNumber(e ast.Expression, s string) string {
	if n, whole := intLiteral(e); whole && n >= math.MinInt32 && n <= math.MaxInt32 {
		return s
	}
	if isIntType(g.goTypeForExpr(e)) {
		minus, _ := stripGroup(e).(*ast.UnaryExpr) // -L& is too large for the smallest LONG
		if g.intBits(e) > 31 || minus != nil && minus.Operator == "-" && g.hasLong(e) {
			return "rt.IntToInt32(" + intOperand(e, s) + ")"
		}
		return s
	}
	return "rt.ToInt32(float64(" + s + "))"
}

// hasLong reports whether the integer expression e is a LONG in BASIC.
func (g *CodeGenerator) hasLong(e ast.Expression) bool {
	e = stripGroup(e)
	switch n := e.(type) {
	case *ast.UnaryExpr:
		return g.hasLong(n.Operand) || strings.EqualFold(n.Operator, "NOT") && !isIntType(g.goTypeForExpr(n.Operand))
	case *ast.BinaryExpr:
		if goComparison(n.Operator) != "" {
			return false
		}
		switch strings.ToUpper(n.Operator) {
		case "\\", "MOD", "AND", "OR", "XOR", "EQV", "IMP": // they give an INTEGER only for two INTEGERs
			if !isIntType(g.goTypeForExpr(n.Left)) || !isIntType(g.goTypeForExpr(n.Right)) {
				return true
			}
		}
		return g.hasLong(n.Left) || g.hasLong(n.Right)
	}
	return g.goTypeForExpr(e) == "int32"
}

// emitIncrBy adds sign (+ or -) amount to a variable; amount nil means 1.
func (g *CodeGenerator) emitIncrBy(variable, amount ast.Expression, sign string) {
	v := g.emitExpr(variable)
	goT := g.goTypeForExpr(variable)
	amtT, amt := goT, "1"
	if amount != nil {
		amtT, amt = g.goTypeForExpr(amount), g.value(amount)
	}
	_, isLiteral := amount.(*ast.NumberLiteral)
	switch {
	case !isIntType(goT) && amount != nil && (!g.isSmall(amount) || goT == "float32" && isIntType(amtT) && g.isDouble(amount)):
		// The pointer evaluates the index of an array element only once.
		sum := &ast.BinaryExpr{Left: variable, Operator: sign, Right: amount}
		left, right := g.promoteNumericPair(variable, amount, "*p_", amt)
		g.writeLinef("{ p_ := &%s; *p_ = %s }", v, checkedFloat(goT, fmt.Sprintf("%s %s %s", left, sign, right), sum))
	case isIntType(goT) || !isLiteral && numericWidth(amtT) > numericWidth(goT):
		// rt.Incr evaluates the index of an array element only once.
		if sign == "+" {
			sign = ""
		}
		g.writeLinef("rt.Incr(&%s, %sfloat64(%s))", v, sign, amt)
	case amount == nil:
		g.writeLinef("%s%s%s", v, sign, sign)
	case isLiteral || amtT == goT:
		g.writeLinef("%s %s= %s", v, sign, amt)
	default:
		g.writeLinef("%s %s= %s(%s)", v, sign, goT, amt)
	}
}
