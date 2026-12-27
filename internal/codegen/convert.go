package codegen

import (
	"fmt"
	"math"
	"math/bits"
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Integer conversion and arithmetic
//
// A Go conversion such as int16(x) truncates a fraction and drops high bits.
// BASIC rounds to the nearest integer (half to even) and raises "Overflow", so
// a value goes through rt.ToInt16 or rt.ToInt32 when it is stored in an INTEGER
// or LONG. Until then +, - and * of integers are calculated as a Go int.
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
		return plain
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
	if goT == "int16" {
		return fmt.Sprintf("rt.ToInt16(float64(%s))", v)
	}
	return fmt.Sprintf("rt.ToInt32(float64(%s))", v)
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
		switch e.Operator {
		case "+", "-":
			return max(l, r) + 1
		case "*":
			return l + r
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
	if onlyLiterals(e) {
		return fmt.Sprintf("(%s %s %s)", left, e.Operator, right)
	}
	if g.intBits(e) > maxIntBits {
		return fmt.Sprintf("(float64(%s) %s float64(%s))", left, e.Operator, right)
	}
	return fmt.Sprintf("(%s %s %s)", intOperand(e.Left, left), e.Operator, intOperand(e.Right, right))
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
	return g.bitOperand(e, g.emitExpr(e))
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
// int(). A fraction is rounded; an integer stays as it is.
func (g *CodeGenerator) wholeNumber(e ast.Expression, s string) string {
	if _, whole := intLiteral(e); whole || isIntType(g.goTypeForExpr(e)) {
		return s
	}
	return "rt.ToInt32(float64(" + s + "))"
}

// hasLong reports whether the integer expression e is a LONG in BASIC.
func (g *CodeGenerator) hasLong(e ast.Expression) bool {
	e = stripGroup(e)
	switch n := e.(type) {
	case *ast.UnaryExpr:
		return g.hasLong(n.Operand)
	case *ast.BinaryExpr:
		return goComparison(n.Operator) == "" && (g.hasLong(n.Left) || g.hasLong(n.Right))
	}
	return g.goTypeForExpr(e) == "int32"
}

// emitIncrBy adds sign (+ or -) amount to a variable; amount nil means 1.
func (g *CodeGenerator) emitIncrBy(variable, amount ast.Expression, sign string) {
	v := g.emitExpr(variable)
	goT := g.goTypeForExpr(variable)
	amtT, amt := goT, "1"
	if amount != nil {
		amtT, amt = g.goTypeForExpr(amount), g.emitExpr(amount)
	}
	_, isLiteral := amount.(*ast.NumberLiteral)
	switch {
	case isIntType(goT) || !isLiteral && numericWidth(amtT) > numericWidth(goT):
		// rt.Incr evaluates the index of an array element only once.
		if sign == "-" {
			amt = "-(" + amt + ")"
		}
		g.writeLinef("rt.Incr(&%s, float64(%s))", v, amt)
	case amount == nil:
		g.writeLinef("%s%s%s", v, sign, sign)
	case isLiteral || amtT == goT:
		g.writeLinef("%s %s= %s", v, sign, amt)
	default:
		g.writeLinef("%s %s= %s(%s)", v, sign, goT, amt)
	}
}
