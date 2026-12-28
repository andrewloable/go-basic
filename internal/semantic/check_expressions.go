package semantic

import (
	"math"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// builtinArgs holds the arguments of the built-in functions: n for a number, s
// for a string and ? for anything. INSTR has a second form with a start position.
var builtinArgs = map[string]string{
	"ABS": "n", "SGN": "n", "INT": "n", "FIX": "n", "CEIL": "n", "SQR": "n",
	"EXP": "n", "EXP2": "n", "EXP10": "n", "LOG": "n", "LOG2": "n", "LOG10": "n",
	"SIN": "n", "COS": "n", "TAN": "n", "ATN": "n", "RND": "n",
	"CINT": "n", "CLNG": "n", "CSNG": "n", "CDBL": "n",
	"LEFT$": "sn", "RIGHT$": "sn", "MID$": "snn", "INSTR": "ss", "ASC": "s",
	"CHR$": "n", "STR$": "n", "VAL": "s", "HEX$": "n", "OCT$": "n", "BIN$": "n",
	"UCASE$": "s", "LCASE$": "s", "LTRIM$": "s", "RTRIM$": "s", "TRIM$": "s",
	"SPACE$": "n", "STRING$": "n?",
	"MKI$": "n", "MKL$": "n", "MKS$": "n", "MKD$": "n",
	"CVI": "s", "CVL": "s", "CVS": "s", "CVD": "s",
	"EOF": "n", "LOC": "n", "LOF": "n", "SEEK": "n", "INPUT$": "nn",
	"POINT": "nn", "PMAP": "nn", "PEEK": "n", "PEN": "n", "STICK": "n", "STRIG": "n", "INP": "n", "SCREEN": "nnn",
	"TAB": "n", "SPC": "n",
}

// optionalArgs is the number of arguments at the end that can be missing.
var optionalArgs = map[string]int{"RND": 1, "MID$": 1, "INPUT$": 1, "POINT": 1, "LBOUND": 1, "UBOUND": 1, "FRE": 1, "POS": 1}

// isExtension reports whether QuickBASIC does not have the function name, so that it is
// a variable in programs written for it.
func isExtension(name string) bool {
	switch name {
	case "CEIL", "EXP2", "EXP10", "LOG2", "LOG10", "BIN$", "TRIM$":
		return true
	}
	return false
}

// specialFunc reports whether name is a built-in function that builtinArgs does
// not have, as its arguments are special.
func specialFunc(name string) bool {
	switch name {
	case "LEN", "FRE", "POS", "LBOUND", "UBOUND":
		return true
	}
	return false
}

// countBuiltin checks the number of arguments of the built-in function name.
func (c *checker) countBuiltin(fc *ast.FunctionCall, name string) {
	most := len(builtinArgs[name])
	switch name {
	case "SCREEN", "INP": // the parser reports them as not supported
		return
	case "INSTR": // the start position comes first
		most = 3
	case "LBOUND", "UBOUND":
		most = 2
	case "LEN", "ENVIRON$", "FRE", "POS":
		most = 1
	}
	if _, ok := builtinVariable(name); most == 0 && !ok {
		return // no built-in function
	}
	least := most - optionalArgs[name]
	if name == "INSTR" {
		least = 2
	}
	switch n := len(fc.Args); {
	case n >= least && n <= most:
	case least == most:
		c.countArgs(fc.BasePos, name, most, n)
	default:
		c.errorf(fc.BasePos, "wrong number of arguments for %s: expected %d or %d, got %d", name, least, most, n)
	}
}

// printItems checks the expressions of PRINT, which can also be TAB and SPC.
func (c *checker) printItems(s *checkScope, exprs ...ast.Expression) {
	for _, e := range exprs {
		if fc, ok := e.(*ast.FunctionCall); ok && c.array(s, fc.Name, false) == nil && (fc.Name == "TAB" || fc.Name == "SPC") {
			c.countBuiltin(fc, fc.Name)
			c.number(s, fc.Args...)
			continue
		}
		c.printable(s, e)
	}
}

func number(single bool) valueType { return valueType{kind: numberKind, single: single} }

// expression checks e and returns its type.
func (c *checker) expression(s *checkScope, e ast.Expression) valueType {
	switch e := e.(type) {
	case *ast.NumberLiteral:
		return number(false)
	case *ast.StringLiteral:
		return valueType{kind: stringKind}
	case *ast.GroupExpr:
		return c.expression(s, e.Inner)
	case *ast.UnaryExpr:
		c.number(s, e.Operand)
		return number(false)
	case *ast.BinaryExpr:
		return c.binary(s, e)
	case *ast.Identifier:
		return c.identifier(s, e)
	case *ast.ArrayAccess:
		return c.arrayAccess(s, e)
	case *ast.FunctionCall:
		return c.functionCall(s, e)
	case *ast.FieldAccessExpression:
		return c.field(s, e.Pos(), e.Object, e.Field)
	}
	return valueType{}
}

// number checks an expression that must be a number.
func (c *checker) number(s *checkScope, exprs ...ast.Expression) {
	c.want(s, valueType{kind: numberKind}, exprs...)
}

// text checks an expression that must be a string.
func (c *checker) text(s *checkScope, exprs ...ast.Expression) {
	c.want(s, valueType{kind: stringKind}, exprs...)
}

func (c *checker) want(s *checkScope, want valueType, exprs ...ast.Expression) {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if t := c.expression(s, e); conflict(t, want) {
			c.mismatch(e.Pos(), "%s is expected, not %s", want, t)
		}
	}
}

// printable checks expressions that can be a number or a string.
func (c *checker) printable(s *checkScope, exprs ...ast.Expression) {
	for _, e := range exprs {
		if t := c.expression(s, e); t.kind == recordKind {
			c.mismatch(e.Pos(), "%s cannot be used as a value", t)
		}
	}
}

func (c *checker) binary(s *checkScope, e *ast.BinaryExpr) valueType {
	left, right := c.expression(s, e.Left), c.expression(s, e.Right)
	if e.Left == nil || e.Right == nil {
		return valueType{}
	}
	op := strings.ToUpper(e.Operator)
	compares := strings.ContainsAny(op, "=<>")
	bad := conflict(left, right)
	for _, t := range []valueType{left, right} {
		bad = bad || t.kind == recordKind || t.kind == stringKind && !compares && op != "+"
	}
	switch {
	case bad && left.kind != unknownKind && right.kind != unknownKind:
		c.mismatch(e.BasePos, "%s %s %s", left, op, right)
	case bad:
		c.mismatch(e.BasePos, "wrong operand of %s", op)
	case op == "+":
		if left.kind == unknownKind {
			left = right
		}
		return valueType{kind: left.kind}
	}
	if op == "+" {
		return valueType{}
	}
	return number(false)
}

// identifier returns the type of a name without parentheses that is read.
func (c *checker) identifier(s *checkScope, id *ast.Identifier) valueType {
	name := strings.ToUpper(id.Name + id.TypeSuffix)
	if t, ok := builtinVariable(name); ok {
		return t
	}
	if c.isResult(s, name) {
		return s.resultType
	}
	if k := s.constant(name); k != nil {
		return c.constType(s, name)
	}
	if _, declared := s.scalars[name]; !declared {
		if p := c.procedureNamed(name); p != nil {
			if p.isSub {
				c.mismatch(id.BasePos, "SUB %s has no value", id.Name)
				return valueType{}
			}
			c.countArgs(id.BasePos, p.name, len(p.params), 0)
			return p.result
		}
		if builtinArgs[name] != "" && !isExtension(name) {
			c.bare = append(c.bare, id)
		}
	}
	return c.scalar(s, name)
}

// builtinVariable returns the type of a built-in function without arguments.
func builtinVariable(name string) (valueType, bool) {
	switch name {
	case "RND", "TIMER", "FREEFILE", "ERR", "ERL", "ERADR", "CSRLIN":
		return number(false), true
	case "INKEY$", "DATE$", "TIME$", "COMMAND$":
		return valueType{kind: stringKind}, true
	}
	return valueType{}, false
}

// countArgs reports a call at pos of name with n arguments instead of want.
func (c *checker) countArgs(pos ast.Position, name string, want, n int) {
	if n != want {
		c.errorf(pos, "wrong number of arguments for %s: expected %d, got %d", name, want, n)
	}
}

// arrayAccess checks A(1), which can also be a call of a FUNCTION.
func (c *checker) arrayAccess(s *checkScope, e *ast.ArrayAccess) valueType {
	name := strings.ToUpper(e.Name + e.TypeSuffix)
	if s.arrays[name] == nil {
		if p := c.function(name); p != nil {
			c.countArgs(e.BasePos, p.name, len(p.params), len(e.Indices))
			c.arguments(s, p, e.Indices)
			return p.result
		}
		if p := c.byName[name]; p != nil {
			c.arguments(s, p, e.Indices)
			c.mismatch(e.BasePos, "SUB %s has no value", e.Name)
			return valueType{}
		}
	}
	a := c.array(s, name, true)
	if len(e.Indices) == 0 {
		c.mismatch(e.BasePos, "the array %s() cannot be used as a value", a.name)
		return valueType{}
	}
	c.number(s, e.Indices...)
	a.uses = append(a.uses, arrayUse{e.BasePos, len(e.Indices)})
	return a.elem
}

// arguments checks the arguments of a call of p.
func (c *checker) arguments(s *checkScope, p *procedure, args []ast.Expression) {
	for i, arg := range args {
		switch {
		case arg == nil:
		case p == nil || i >= len(p.params):
			c.expression(s, arg)
		case p.arrays[i] != nil:
			c.arrayArgument(s, arg, p.arrays[i])
		default:
			param := p.params[i]
			want := p.scope.scalars[strings.ToUpper(param.Name)]
			if id, ok := arg.(*ast.Identifier); ok && !strings.EqualFold(id.Name, "RND") { // the procedure can change it
				c.assigned[scoped(s, strings.ToUpper(id.Name+id.TypeSuffix))] = id.BasePos
			}
			if t := c.expression(s, arg); conflict(t, want) {
				c.mismatch(arg.Pos(), "the parameter %s of %s is %s, not %s", param.Name, p.name, want, t)
			}
			c.checkOverflow(s, want, arg)
		}
	}
}

// functionCall checks a call of a built-in function, a FUNCTION, a DEF FN or a SUB.
func (c *checker) functionCall(s *checkScope, fc *ast.FunctionCall) valueType {
	name := strings.ToUpper(fc.Name)
	if name == ast.UsingFunc {
		if len(fc.Args) > 0 {
			c.text(s, fc.Args[0])
			c.printable(s, fc.Args[1:]...)
		}
		return valueType{kind: stringKind}
	}
	if a := c.array(s, name, false); a != nil { // DIM POS(5)
		c.number(s, fc.Args...)
		return valueType{}
	}
	p := c.byName[name]
	if p == nil {
		p = c.function(name)
	}
	if p != nil {
		c.countArgs(fc.BasePos, fc.Name, len(p.params), len(fc.Args))
		c.arguments(s, p, fc.Args)
		return p.result
	}
	if sym := c.table.GlobalScope.Symbols[name]; sym != nil && sym.Params != nil { // only DECLARE
		c.countArgs(fc.BasePos, fc.Name, len(sym.Params), len(fc.Args))
	}
	if base := baseName(name); base != name && (builtinArgs[base] != "" && !isExtension(base) || specialFunc(base)) {
		c.errorf(fc.BasePos, "%s is a function without a type suffix", base)
		return valueType{}
	}
	c.countBuiltin(fc, name)
	c.called[scoped(s, name)] = true
	switch name {
	case "TAB", "SPC":
		c.errorf(fc.BasePos, "%s can only be an item of PRINT", name)
		return valueType{}
	case "LBOUND", "UBOUND":
		if len(fc.Args) > 1 {
			c.number(s, fc.Args[1:]...)
			a := c.array(s, wholeArrayName(fc.Args[0]), false)
			if dim, ok := c.constValue(s, fc.Args[1], 0); ok && a != nil && a.isParam && (dim < 0.5 || dim > 60) {
				c.errorf(fc.BasePos, "%s: an array has 1 to 60 dimensions", name)
			} else if ok && a != nil && a.isParam {
				c.bounds = append(c.bounds, boundsUse{fc.BasePos, name, a, int(math.RoundToEven(dim))})
			}
		}
		return number(false)
	case "FRE", "POS":
		for _, arg := range fc.Args {
			c.expression(s, arg)
		}
		return number(false)
	case "LEN":
		for _, arg := range fc.Args {
			t := c.expression(s, arg)
			switch arg.(type) {
			case *ast.Identifier, *ast.ArrayAccess, *ast.FieldAccessExpression:
				continue // LEN of a numeric variable is its size
			}
			if t.kind == numberKind {
				c.mismatch(arg.Pos(), "LEN requires a string or a variable")
			}
		}
		return number(false)
	case "ENVIRON$":
		for _, arg := range fc.Args {
			if c.expression(s, arg).kind == numberKind {
				c.errorf(arg.Pos(), "ENVIRON$ with a number is not supported")
			}
		}
		return valueType{kind: stringKind}
	}
	if strings.HasPrefix(name, "FN") {
		c.arguments(s, nil, fc.Args)
		c.errorf(fc.BasePos, "undefined function %s", fc.Name)
		return valueType{}
	}
	want := builtinArgs[name]
	if name == "INSTR" && len(fc.Args) == 3 {
		want = "nss"
	}
	for i, arg := range fc.Args {
		switch {
		case i < len(want) && want[i] == 'n':
			c.number(s, arg)
		case i < len(want) && want[i] == 's':
			c.text(s, arg)
		default:
			c.expression(s, arg)
		}
	}
	switch {
	case strings.HasSuffix(name, "$"):
		return valueType{kind: stringKind}
	case want != "":
		return number(false)
	}
	if t, ok := builtinVariable(name); ok {
		return t
	}
	return valueType{}
}

// field checks the access to a field of object and returns the type of the field.
func (c *checker) field(s *checkScope, pos ast.Position, object ast.Expression, field string) valueType {
	t := c.expression(s, object)
	switch t.kind {
	case unknownKind:
		return valueType{}
	case recordKind:
		for _, f := range c.types[t.record].Fields {
			if strings.EqualFold(baseName(f.Name), baseName(field)) {
				return c.typeNamed(f.TypeName, f.Name)
			}
		}
		c.errorf(pos, "TYPE %s has no field %s", t.record, field)
		return valueType{}
	}
	c.mismatch(pos, "%s has no field %s", t, field)
	return valueType{}
}

// target checks a variable that gets a new value and returns its type.
func (c *checker) target(s *checkScope, e ast.Expression) valueType {
	switch e := e.(type) {
	case nil:
		return valueType{}
	case *ast.ArrayAccess:
		name := strings.ToUpper(e.Name + e.TypeSuffix)
		if p := c.function(name); p != nil && s.arrays[name] == nil {
			c.duplicateProc(e.BasePos, e.Name, p)
			return valueType{}
		}
		return c.expression(s, e)
	case *ast.FieldAccessExpression:
		return c.expression(s, e)
	case *ast.FunctionCall:
		if c.array(s, strings.ToUpper(e.Name), false) != nil {
			return c.expression(s, e)
		}
	case *ast.Identifier:
		name := strings.ToUpper(e.Name + e.TypeSuffix)
		if _, ok := builtinVariable(name); ok {
			c.errorf(e.BasePos, "a variable is expected, but %s is a function", name)
			return valueType{}
		}
		c.assigned[scoped(s, name)] = e.BasePos
		if c.isResult(s, name) {
			return s.resultType
		}
		if s.constant(name) != nil {
			c.duplicate(e.BasePos, e.Name, "a constant")
			return valueType{}
		}
		if _, declared := s.scalars[name]; !declared {
			if p := c.procedureNamed(name); p != nil {
				c.duplicateProc(e.BasePos, e.Name, p)
				return valueType{}
			}
		}
		return c.scalar(s, name)
	}
	c.expression(s, e)
	c.errorf(e.Pos(), "a variable is expected")
	return valueType{}
}

// assign checks that value fits into a variable of type t.
func (c *checker) assign(s *checkScope, pos ast.Position, t valueType, value ast.Expression) {
	if value == nil {
		return
	}
	if v := c.expression(s, value); conflict(t, v) {
		c.mismatch(pos, "%s cannot be assigned to %s variable", v, t)
	}
	c.checkOverflow(s, t, value)
}

// checkOverflow reports a constant value that is too large for a SINGLE variable.
func (c *checker) checkOverflow(s *checkScope, t valueType, value ast.Expression) {
	if v, ok := c.constValue(s, value, 0); ok && t.single && math.IsInf(float64(float32(v)), 0) {
		c.errorf(value.Pos(), "overflow: the value does not fit in a SINGLE variable")
	}
}

// constValue returns the value of a constant numeric expression.
func (c *checker) constValue(s *checkScope, e ast.Expression, depth int) (float64, bool) {
	if depth > 100 {
		return 0, false
	}
	switch e := e.(type) {
	case *ast.NumberLiteral:
		return e.Value, true
	case *ast.GroupExpr:
		return c.constValue(s, e.Inner, depth+1)
	case *ast.UnaryExpr:
		v, ok := c.constValue(s, e.Operand, depth+1)
		return -v, ok && e.Operator == "-"
	case *ast.BinaryExpr:
		a, okA := c.constValue(s, e.Left, depth+1)
		b, okB := c.constValue(s, e.Right, depth+1)
		if !okA || !okB {
			return 0, false
		}
		switch e.Operator {
		case "+":
			return a + b, true
		case "-":
			return a - b, true
		case "*":
			return a * b, true
		}
	case *ast.Identifier:
		name := strings.ToUpper(e.Name + e.TypeSuffix)
		k := s.constant(name)
		if v := c.constValues[k]; v != nil && v.busy && s.main != nil && s.main.consts[name] != nil {
			k = s.main.consts[name] // CONST A = A + 1 in a SUB
		}
		if k != nil {
			return c.namedConst(s, k)
		}
	case *ast.FunctionCall: // the parser adds it to CONST N% = 5
		if len(e.Args) == 1 {
			v, ok := c.constValue(s, e.Args[0], depth+1)
			switch e.Name {
			case "CINT", "CLNG":
				return math.RoundToEven(v), ok
			case "CSNG", "CDBL":
				return v, ok
			}
		}
	}
	return 0, false
}

// constResult is the value of a constant. ok is false if it is not known; busy is
// true while it is calculated.
type constResult struct {
	value    float64
	ok, busy bool
}

// namedConst returns the value of the constant k, which s sees. It calculates it
// only once, and reports a constant that uses itself.
func (c *checker) namedConst(s *checkScope, k *ast.ConstStatement) (float64, bool) {
	r := c.constValues[k]
	switch {
	case r == nil:
		r = &constResult{busy: true}
		c.constValues[k] = r
		if s.main != nil && s.main.consts[strings.ToUpper(k.Name)] == k {
			s = s.main
		}
		r.value, r.ok = c.constValue(s, k.Value, 0)
		r.busy = false
	case r.busy:
		c.errorf(k.BasePos, "the constant %s uses itself", k.Name)
	}
	return r.value, r.ok
}
