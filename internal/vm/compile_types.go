package vm

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Variable types
//
// Values carry their own type at runtime, but a variable that is declared as
// INTEGER, LONG or STRING converts what is stored in it, and a string variable
// starts as "".  The types are known at compile time: emit adds an OpConvert
// before a store, and marks the names of string variables in the Chunk.
// ---------------------------------------------------------------------------

// asTypes maps the type names of AS clauses to type suffixes.
var asTypes = map[string]byte{
	"INTEGER": '%',
	"LONG":    '&',
	"SINGLE":  '!',
	"DOUBLE":  '#',
	"STRING":  '$',
}

// declareType records the AS clause of a variable; asType may be "".
func (c *Compiler) declareType(idx int32, asType string) {
	asType = strings.ToUpper(asType)
	if t, ok := asTypes[asType]; ok {
		c.varTypes[idx] = t
	} else if _, ok := c.typeDefMap[asType]; ok {
		c.recVars[idx] = asType
	}
}

// markDims records the number of indexes of an array, for its implicit DIM.
func (c *Compiler) markDims(idx int32, n int) {
	if c.chunk.ArrayDims == nil {
		c.chunk.ArrayDims = make(map[int32]int)
	}
	c.chunk.ArrayDims[idx] = n
	if c.typeOf(idx) == '$' {
		c.chunk.markString(idx)
	}
}

// declareFieldType records the type of a field of a TYPE record.  It is 0 when it
// is not known, because DEFINT and the like do not apply to fields.
func (c *Compiler) declareFieldType(idx int32, record, field string) {
	var t byte
	for _, f := range c.flatFields(record) {
		name := strings.ToUpper(f.Name)
		if stripSuffix(name) != field {
			continue
		}
		if f.Length != nil {
			c.setFixed(idx, f.Length, 0) // a literal, see collectTypes
		}
		t = asTypes[strings.ToUpper(f.TypeName)]
		if t == 0 && name != field {
			t = name[len(name)-1]
		}
	}
	c.varTypes[idx] = t
}

// typeOf returns the type suffix of a variable, or 0 when it has no declared type.
// idx is the constant pool index of the name.
func (c *Compiler) typeOf(idx int32) byte {
	if t, ok := c.varTypes[idx]; ok {
		return t
	}
	name := c.chunk.Constants[idx].Str
	name = name[strings.LastIndexByte(name, ':')+1:] // STATIC variables are "SUB:NAME"
	if name == "" || strings.HasPrefix(name, "__") {
		return 0
	}
	if last := name[len(name)-1]; strings.IndexByte(typeSuffixes, last) >= 0 {
		return last
	}
	if ch := name[0]; ch >= 'A' && ch <= 'Z' && c.defTypeMap[ch-'A'] != "" {
		return c.defTypeMap[ch-'A'][0]
	}
	return 0
}

// valueType is typeOf with the default type for a variable without a type.
func (c *Compiler) valueType(idx int32) byte {
	if t := c.typeOf(idx); t != 0 {
		return t
	}
	return '!'
}

// emitConvert converts the top of the stack to the type of a variable.
func (c *Compiler) emitConvert(idx int32, line int) {
	t := c.typeOf(idx)
	if name := c.chunk.Constants[idx].Str; t == 0 && !strings.HasPrefix(name, "__") && !strings.Contains(name, ".") {
		t = '!' // the default; hidden variables and unknown fields keep the value
	}
	if t != 0 {
		c.emit(OpConvert, int32(t), line)
	}
	c.emitFix(idx, line)
}

// emitParse converts a DATA item or a field of a file to a string or a number.
func (c *Compiler) emitParse(isStr bool, line int) {
	kind := int32('#')
	if isStr {
		kind = '$'
	}
	c.emit(OpParse, kind, line)
}

// isStringTarget reports whether target is a string variable, field or element.
func (c *Compiler) isStringTarget(target ast.Expression) bool {
	switch t := target.(type) {
	case *ast.Identifier:
		return c.typeOf(c.getVarIndex(t.Name+t.TypeSuffix)) == '$'
	case *ast.ArrayAccess:
		return c.typeOf(c.getArrayIndex(t.Name+t.TypeSuffix)) == '$'
	case *ast.FieldAccessExpression:
		if ref, ok := c.fieldRef(t); ok {
			return c.typeOf(ref.idx) == '$'
		}
	}
	return false
}
