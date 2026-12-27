package vm

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Records: variables of a TYPE
//
// The VM has no record values. Each field is a variable of its own: P.X, or
// P.I.X for a record in a record. A field of an array of records is an array:
// R(1).X is element 1 of the array R.X.
// ---------------------------------------------------------------------------

// maxRecordDepth limits records in records, for a TYPE that contains itself.
const maxRecordDepth = 32

// flatFields returns the fields of a TYPE. A field that is a record is replaced
// by its own fields, with names such as I.X.
func (c *Compiler) flatFields(typeName string) []ast.TypeField {
	return c.appendFields(nil, typeName, "", 0)
}

func (c *Compiler) appendFields(out []ast.TypeField, typeName, prefix string, depth int) []ast.TypeField {
	if depth > maxRecordDepth {
		c.addError("TYPE %s contains itself", typeName)
		return out
	}
	for _, f := range c.typeDefMap[strings.ToUpper(typeName)] {
		if _, nested := c.typeDefMap[strings.ToUpper(f.TypeName)]; nested {
			before := len(c.errors)
			out = c.appendFields(out, f.TypeName, prefix+f.Name+".", depth+1)
			if len(c.errors) > before {
				return out
			}
			continue
		}
		f.Name = prefix + f.Name
		out = append(out, f)
	}
	return out
}

// fieldRef is the variable or the array element of a field.
type fieldRef struct {
	idx     int32            // constant pool index of the variable or array
	indices []ast.Expression // of the element, nil for a variable
}

// op selects the opcode for a variable or for an array element.
func (r fieldRef) op(scalar, element Opcode) Opcode {
	if len(r.indices) > 0 {
		return element
	}
	return scalar
}

// fieldPath splits P.I.X into the variable P (with arrayMark for an array), its TYPE ("" if it is not a
// record), the path I.X and the indices of P.
func (c *Compiler) fieldPath(e ast.Expression) (owner, typeName, path string, indices []ast.Expression, ok bool) {
	switch e := e.(type) {
	case *ast.Identifier:
		owner = strings.ToUpper(e.Name + e.TypeSuffix)
	case *ast.ArrayAccess:
		owner = strings.ToUpper(e.Name + e.TypeSuffix)
		if len(e.Indices) == 0 || c.findArrayProc(owner) != nil {
			return "", "", "", nil, false
		}
		owner += arrayMark
		indices = e.Indices
	case *ast.GroupExpr:
		return c.fieldPath(e.Inner)
	case *ast.FieldAccessExpression:
		owner, typeName, path, indices, ok = c.fieldPath(e.Object)
		if path != "" {
			path += "."
		}
		return owner, typeName, path + strings.ToUpper(e.Field), indices, ok
	default:
		return "", "", "", nil, false
	}
	return owner, c.recVars[c.scopedIndex(owner, strings.TrimSuffix(owner, arrayMark))], "", indices, true
}

// recordOf returns the TYPE of the whole record that e names, or "".
func (c *Compiler) recordOf(e ast.Expression) string {
	_, typeName, path, _, ok := c.fieldPath(e)
	if !ok || path == "" {
		return typeName
	}
	for _, name := range strings.Split(path, ".") {
		next := ""
		for _, f := range c.typeDefMap[typeName] {
			if _, nested := c.typeDefMap[strings.ToUpper(f.TypeName)]; nested && strings.EqualFold(f.Name, name) {
				next = strings.ToUpper(f.TypeName)
			}
		}
		typeName = next
	}
	return typeName
}

// fieldRef finds the variable of a field. It reports an error and returns false
// if there is none.
func (c *Compiler) fieldRef(e *ast.FieldAccessExpression) (fieldRef, bool) {
	line := e.Pos().Line
	owner, typeName, path, indices, ok := c.fieldPath(e)
	if !ok || typeName == "" && len(indices) > 0 {
		c.addError("a field of a value that is not a record is not supported by the VM at line %d", line)
		return fieldRef{}, false
	}
	if typeName != "" {
		known := false
		for _, f := range c.flatFields(typeName) {
			known = known || strings.EqualFold(stripSuffix(f.Name), path)
		}
		if !known {
			c.addError("TYPE %s has no simple field %s at line %d", typeName, path, line)
			return fieldRef{}, false
		}
	}
	return fieldRef{idx: c.fieldIndex(owner, path), indices: indices}, true
}

// compileRecordLen pushes the length of a record in a file.
func (c *Compiler) compileRecordLen(typeName string, line int) {
	size := 0
	for _, f := range c.flatFields(typeName) {
		t := asTypes[strings.ToUpper(f.TypeName)]
		if t == 0 {
			t = f.Name[len(f.Name)-1]
		}
		switch t {
		case '%':
			size += 2
		case '&', '!':
			size += 4
		case '#':
			size += 8
		default:
			if f.Length == nil {
				c.addError("LEN: field %s of TYPE %s has no fixed length at line %d", f.Name, typeName, line)
				return
			}
			n, _ := c.constLength(f.Length, line)
			size += n
		}
	}
	c.emit(OpPush, c.addConstant(IntVal(int64(size))), line)
}

// fixIndexes stores the indices of the array element in e in temporaries, so
// that they are evaluated only once.
func (c *Compiler) fixIndexes(e ast.Expression) ast.Expression {
	switch e := e.(type) {
	case *ast.GroupExpr:
		return c.fixIndexes(e.Inner)
	case *ast.FieldAccessExpression:
		return &ast.FieldAccessExpression{BasePos: e.BasePos, Object: c.fixIndexes(e.Object), Field: e.Field}
	case *ast.ArrayAccess:
		fixed := *e
		fixed.Indices = nil
		for _, idx := range e.Indices {
			c.compileExpression(idx)
			tmp := c.newTemp("index")
			c.emit(OpStore, tmp, e.Pos().Line)
			fixed.Indices = append(fixed.Indices, &ast.Identifier{BasePos: e.BasePos, Name: c.chunk.Constants[tmp].Str})
		}
		return &fixed
	}
	return e
}

// compileRecordCopy compiles dst = src if one of them is a whole record, and
// reports whether it did.
func (c *Compiler) compileRecordCopy(dst, src ast.Expression, line int) bool {
	dstType, srcType := c.recordOf(dst), c.recordOf(src)
	if dstType == "" && srcType == "" {
		return false
	}
	if dstType != srcType {
		c.addError("type mismatch: a record can be assigned only to a record of the same TYPE at line %d", line)
		return true
	}
	dst, src = c.fixIndexes(dst), c.fixIndexes(src)
	for _, f := range c.flatFields(dstType) {
		to := &ast.FieldAccessExpression{BasePos: dst.Pos(), Object: dst, Field: f.Name}
		from := &ast.FieldAccessExpression{BasePos: src.Pos(), Object: src, Field: f.Name}
		c.compileStoreTo(to, "assignment", line, func() { c.compileExpression(from) })
	}
	return true
}
