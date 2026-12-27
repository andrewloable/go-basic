package semantic

import (
	"math"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Constants, DIM, SHARED and TYPE
// ---------------------------------------------------------------------------

// constType returns the type of the constant name, which exists in s.
func (c *checker) constType(s *checkScope, name string) valueType {
	seen := make(map[*ast.ConstStatement]bool)
	var typeOf func(e ast.Expression) valueType
	typeOf = func(e ast.Expression) valueType {
		switch e := e.(type) {
		case *ast.StringLiteral:
			return valueType{kind: stringKind}
		case *ast.NumberLiteral, *ast.UnaryExpr:
			return number(false)
		case *ast.GroupExpr:
			return typeOf(e.Inner)
		case *ast.BinaryExpr:
			if e.Operator == "+" {
				return typeOf(e.Left)
			}
			return number(false)
		case *ast.FunctionCall:
			switch {
			case strings.HasSuffix(e.Name, "$"):
				return valueType{kind: stringKind}
			case builtinArgs[strings.ToUpper(e.Name)] != "":
				return number(false)
			}
		case *ast.Identifier:
			if k := s.constant(strings.ToUpper(e.Name + e.TypeSuffix)); k != nil && !seen[k] {
				seen[k] = true
				return typeOf(k.Value)
			}
		}
		return valueType{}
	}
	return typeOf(s.constant(name).Value)
}

// constStatement checks the name and the value of a constant.
func (c *checker) constStatement(s *checkScope, st *ast.ConstStatement) {
	name := strings.ToUpper(st.Name)
	c.printable(s, st.Value)
	errs := len(c.errs)
	c.namedConst(s, st)
	c.before = st
	id := c.variableIn(s, st.Value)
	c.before = nil
	if id != nil && len(c.errs) == errs {
		c.errorf(id.BasePos, "the value is not a constant expression: %s is no constant", id.Name+id.TypeSuffix)
	}
	if p := c.procedureNamed(name); p != nil {
		c.duplicateProc(st.BasePos, st.Name, p)
	} else if s.params[name] {
		c.duplicate(st.BasePos, st.Name, "a parameter")
	}
}

// duplicateConsts reports the second CONST for a name in one list of statements.
func (c *checker) duplicateConsts(stmts []ast.Statement) {
	seen := make(map[string]bool)
	for _, stmt := range stmts {
		if k, ok := stmt.(*ast.ConstStatement); ok {
			name := strings.ToUpper(k.Name)
			if seen[name] {
				c.duplicate(k.BasePos, k.Name, "a constant")
			}
			seen[name] = true
		}
		for _, block := range blocksOf(stmt) {
			c.duplicateConsts(block)
		}
	}
}

// declaration checks one variable in DIM, REDIM, STATIC, LOCAL, COMMON or SHARED.
func (c *checker) declaration(s *checkScope, d ast.DimDecl, isArray bool) {
	name := strings.ToUpper(d.Name + d.TypeSuffix)
	switch {
	case !isArray && s.consts[name] != nil:
		c.duplicate(d.BasePos, d.Name, "a constant")
	default:
		c.variableName(s, d.BasePos, d.Name+d.TypeSuffix, isArray)
	}
	for _, r := range d.Dimensions {
		c.number(s, r.Lower, r.Upper)
		lower, known := 0.0, r.Lower == nil
		if !known {
			lower, known = c.constValue(s, r.Lower, 0)
		}
		if upper, ok := c.constValue(s, r.Upper, 0); ok && known && math.RoundToEven(upper) < math.RoundToEven(lower) {
			c.errorf(r.BasePos, "the upper bound of %s is less than the lower bound", d.Name)
		}
	}
	c.asType(d.BasePos, d.ElementType)
	c.stringLength(s, d.StringLength)
}

// variableName reports the name of a declared variable that is a procedure too.
func (c *checker) variableName(s *checkScope, pos ast.Position, name string, isArray bool) {
	key := strings.ToUpper(name)
	p := c.procedureNamed(key)
	if p == nil && isArray {
		p = c.function(key) // A%(1) is a call of FUNCTION A AS INTEGER
	}
	if p != nil && (p.scope != s || p.isSub || !s.params[key]) {
		c.duplicateProc(pos, name, p)
	}
}

func (c *checker) asType(pos ast.Position, name string) {
	if name != "" && c.typeNamed(name, "").kind == unknownKind {
		c.errorf(pos, "undefined TYPE %s", name)
	}
}

// stringLength checks the length in STRING * n.
func (c *checker) stringLength(s *checkScope, e ast.Expression) {
	if e == nil {
		return
	}
	c.number(s, e)
	if v, ok := c.constValue(s, e, 0); ok {
		if v < 1 {
			c.errorf(e.Pos(), "the length of a string must be 1 or more")
		}
		return
	}
	if id := c.variableIn(s, e); id != nil {
		c.errorf(id.BasePos, "the length of a string must be a constant, but %s is a variable", id.Name)
	}
}

// variableIn returns a name in the expression that is no constant and no
// built-in function, or nil.
func (c *checker) variableIn(s *checkScope, e ast.Expression) *ast.Identifier {
	switch e := e.(type) {
	case *ast.Identifier:
		name := strings.ToUpper(e.Name + e.TypeSuffix)
		k := s.constant(name)
		if k != nil && c.before != nil && !isBefore(k.BasePos, c.before.BasePos) {
			k = nil // a constant that comes later
			if s.main != nil && s.consts[name] != nil {
				k = s.main.consts[name]
			}
		}
		if _, builtin := builtinVariable(name); !builtin && k == nil {
			return e
		}
	case *ast.ArrayAccess:
		return &ast.Identifier{BasePos: e.BasePos, Name: e.Name, TypeSuffix: e.TypeSuffix}
	case *ast.FunctionCall:
		for _, arg := range e.Args {
			if id := c.variableIn(s, arg); id != nil {
				return id
			}
		}
	case *ast.GroupExpr:
		return c.variableIn(s, e.Inner)
	case *ast.UnaryExpr:
		return c.variableIn(s, e.Operand)
	case *ast.BinaryExpr:
		if id := c.variableIn(s, e.Left); id != nil {
			return id
		}
		return c.variableIn(s, e.Right)
	}
	return nil
}

func isBefore(a, b ast.Position) bool {
	return a.Line < b.Line || a.Line == b.Line && a.Column < b.Column
}

func (c *checker) scopeStatement(s *checkScope, st *ast.ScopeStatement) {
	if st.Modifier == "SHARED" && s.main == nil {
		c.errorf(st.BasePos, "SHARED is allowed only in a SUB, FUNCTION or DEF FN; use DIM SHARED or COMMON SHARED here")
		return
	}
	for i, v := range st.Variables {
		if v == "" || i >= len(st.Decls) || i >= len(st.IsArray) {
			continue // SUB name STATIC
		}
		if d := st.Decls[i]; st.Modifier == "SHARED" && !st.IsArray[i] && c.main.consts[strings.ToUpper(v)] != nil {
			c.duplicate(d.BasePos, d.Name, "a constant")
		} else {
			c.declaration(s, d, st.IsArray[i])
		}
	}
}

// typeBlock checks a TYPE block.
func (c *checker) typeBlock(s *checkScope, t *ast.TypeBlockStatement) {
	name := strings.ToUpper(t.Name)
	switch {
	case c.types[name] != t:
		c.duplicate(t.BasePos, t.Name, "a TYPE")
	case len(t.Fields) == 0:
		c.errorf(t.BasePos, "TYPE %s has no fields", t.Name)
	case c.contains(t, name, make(map[string]bool)):
		c.errorf(t.BasePos, "TYPE %s contains itself", t.Name)
	}
	fields := make(map[string]bool)
	for _, f := range t.Fields {
		if key := strings.ToUpper(f.Name); fields[key] {
			c.duplicate(f.BasePos, f.Name, "twice a field of TYPE "+t.Name)
		} else {
			fields[key] = true
		}
		c.asType(f.BasePos, f.TypeName)
		c.stringLength(s, f.Length)
	}
}

// contains reports whether a record of TYPE t has a record of TYPE name inside.
func (c *checker) contains(t *ast.TypeBlockStatement, name string, seen map[string]bool) bool {
	for _, f := range t.Fields {
		inner := strings.ToUpper(f.TypeName)
		if inner == name {
			return true
		}
		if block := c.types[inner]; block != nil && !seen[inner] {
			seen[inner] = true
			if c.contains(block, name, seen) {
				return true
			}
		}
	}
	return false
}
