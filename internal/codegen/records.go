package codegen

import (
	"fmt"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Records: variables of a TYPE
//
// A TYPE becomes a Go struct, so that Go copies a record as BASIC does. The
// type of a record is known from the Go type of its variable, which follows the
// scope rules in variables.go.
// ---------------------------------------------------------------------------

const recordSuffix = "_type"

// goTypeName returns the Go name of a TYPE. The suffix keeps it apart from
// variables and procedures, which can have the same name in BASIC.
func goTypeName(name string) string {
	return sanitizeGoIdent(strings.ToUpper(name)) + recordSuffix
}

// isRecordType reports whether the Go type is that of a TYPE.
func isRecordType(goT string) bool {
	return strings.HasSuffix(goT, recordSuffix) && !strings.HasPrefix(goT, "[]")
}

// recordType returns the TYPE of the record that e names, or nil.
func (g *CodeGenerator) recordType(e ast.Expression) *ast.TypeBlockStatement {
	goT := g.goTypeForExpr(e)
	if !isRecordType(goT) || g.program == nil {
		return nil
	}
	for _, stmt := range g.program.Statements {
		if t, ok := stmt.(*ast.TypeBlockStatement); ok && goTypeName(t.Name) == goT {
			return t
		}
	}
	return nil
}

// recordField returns the definition of the field that e names, or nil.
func (g *CodeGenerator) recordField(e *ast.FieldAccessExpression) *ast.TypeField {
	rec := g.recordType(e.Object)
	if rec == nil {
		return nil
	}
	for i := range rec.Fields {
		if strings.EqualFold(rec.Fields[i].Name, e.Field) {
			return &rec.Fields[i]
		}
	}
	return nil
}

// isRecordCopy reports whether value is a whole record that is stored in a
// variable of Go type goT, which needs no conversion. If only one of them is a
// record, or their TYPEs differ, it reports an error.
func (g *CodeGenerator) isRecordCopy(pos ast.Position, goT string, value ast.Expression) bool {
	valT := g.goTypeForExpr(value)
	if !isRecordType(goT) && !isRecordType(valT) {
		return false
	}
	if goT != valT {
		g.fail(pos, "type mismatch: a record can be assigned only to a record of the same TYPE")
	}
	return true
}

// recordSize returns a Go expression for the length of a record in a file.
func (g *CodeGenerator) recordSize(pos ast.Position, typ string, depth int) string {
	block := g.typeBlock(typ)
	if block == nil || depth > 32 {
		g.fail(pos, "TYPE %s contains itself", typ)
		return "0"
	}
	sizes := map[string]string{"int16": "2", "int32": "4", "float32": "4", "float64": "8"}
	parts := []string{"0"}
	for _, f := range block.Fields {
		size, ok := sizes[g.goTypeForParamType(f.TypeName, f.Name)]
		switch {
		case ok:
		case f.Length != nil:
			size = g.intExpr(g.mainLength(f.Length))
		case g.typeBlock(f.TypeName) != nil:
			size = g.recordSize(pos, f.TypeName, depth+1)
		default:
			g.fail(pos, "LEN: field %s of TYPE %s has no fixed length", f.Name, typ)
		}
		parts = append(parts, size)
	}
	return strings.Join(parts, " + ")
}

// zeroOf returns a Go expression for the zero value that keeps the type.
func zeroOf(goT string) string { return fmt.Sprintf("*new(%s)", goT) }

// rootVar returns the variable that e names or is a field of, or nil.
func rootVar(e ast.Expression) *ast.Identifier {
	for {
		switch x := e.(type) {
		case *ast.Identifier:
			return x
		case *ast.FieldAccessExpression:
			e = x.Object
		default:
			return nil
		}
	}
}

// ---------------------------------------------------------------------------
// STATIC, SHARED, LOCAL and COMMON with an AS type or bounds
// ---------------------------------------------------------------------------

// arrayDecls returns the declarations with bounds: STATIC A(5).
func arrayDecls(s *ast.ScopeStatement) []ast.DimDecl {
	var decls []ast.DimDecl
	for _, d := range s.Decls {
		if len(d.Dimensions) > 0 {
			decls = append(decls, d)
		}
	}
	return decls
}

// typedDecls returns the declarations with bounds or an AS type.
func typedDecls(s *ast.ScopeStatement) []ast.DimDecl {
	var decls []ast.DimDecl
	for i, d := range s.Decls {
		if len(d.Dimensions) > 0 || d.ElementType != "" && !s.IsArray[i] {
			decls = append(decls, d)
		}
	}
	return decls
}

// hoistScopeDecls declares the variables of s that have bounds or an AS type.
// stmts is the block that contains s.
func (g *CodeGenerator) hoistScopeDecls(s *ast.ScopeStatement, stmts []ast.Statement) {
	if s.Modifier == "SHARED" {
		return // see addSharedVar
	}
	for _, d := range typedDecls(s) {
		g.addHoistedVar(g.declName(d), g.goTypeForDim(d))
	}
	for i, d := range s.Decls {
		if len(d.Dimensions) > 0 || d.ElementType == "" || !s.IsArray[i] {
			continue
		}
		// STATIC A() AS INTEGER: a DIM can follow; without one the array has
		// the implicit bounds.
		name, dims, elem := g.arrayName(d.Name+d.TypeSuffix), 1, g.goTypeForDecl(d)
		if u := g.arrays[mangleName(d.Name+d.TypeSuffix)]; u != nil {
			dims = max(dims, u.dims)
		}
		known := len(g.hoistedVars)
		g.addHoistedVar(name, strings.Repeat("[]", dims)+elem)
		dimmed := make(map[string]bool)
		g.addDimNames(stmts, dimmed)
		if len(g.hoistedVars) > known && !dimmed[name] {
			g.autoArrays = append(g.autoArrays, autoArray{name, elem, dims})
		}
	}
}

// sharedType returns the Go type of a scalar that is not declared in the main
// program: that of a SHARED name AS type in any procedure, else goT.
func (g *CodeGenerator) sharedType(name, goT string) string {
	found := false
	walkNodes(g.program.Statements, func(n any) bool {
		if s, ok := n.(*ast.ScopeStatement); ok && s.Modifier == "SHARED" {
			for _, d := range typedDecls(s) {
				if !found && strings.EqualFold(d.Name+d.TypeSuffix, name) {
					goT, found = g.goTypeForDecl(d), true
				}
			}
		}
		return true
	})
	return goT
}
