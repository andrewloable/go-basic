package codegen

import (
	"fmt"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Variables that the file statements access by address: GET, PUT, FIELD, LSET
// ---------------------------------------------------------------------------

// targetOr returns target, or the scalar variable name if target is nil.
func targetOr(target ast.Expression, name string) ast.Expression {
	if target != nil {
		return target
	}
	base := strings.TrimRight(name, "%&!#$")
	return &ast.Identifier{Name: base, TypeSuffix: name[len(base):]}
}

// emitRef returns a Go expression for the address of a BASIC variable.
func (g *CodeGenerator) emitRef(pos ast.Position, v ast.Expression) string {
	switch e := v.(type) {
	case *ast.Identifier:
		if g.isResultVar(e) {
			return "&" + g.funcRetVar
		}
		name := mangleName(e.Name + e.TypeSuffix)
		if g.paramsByRef[name] {
			return name
		}
		if g.emitExpr(e) == name { // else a function such as DATE$
			return "&" + name
		}
	case *ast.ArrayAccess:
		if s := g.emitExpr(e); strings.HasSuffix(s, "]") { // else a call or a whole array
			return "&" + s
		}
	case *ast.FieldAccessExpression:
		if g.emitRef(pos, e.Object) != "nil" {
			return "&" + g.emitExpr(e)
		}
		return "nil"
	}
	g.fail(pos, "a variable or an array element is expected in this statement")
	return "nil"
}

// emitTransfer emits GET or PUT with a variable. A record is passed as the
// list of its fields.
func (g *CodeGenerator) emitTransfer(fn, args string, pos ast.Position, v ast.Expression) {
	_, length := g.declaredType(v)
	ref := g.emitRef(pos, v)
	rec := g.recordType(v)
	if rec == nil {
		g.emitChecked(fmt.Sprintf("fm.%s(%s, %s)", fn, args, g.varRef(ref, length)))
		return
	}
	g.writeLine("{")
	g.indent++
	g.writeLinef("p_ := %s", ref)
	g.emitChecked(fmt.Sprintf("fm.%s(%s, %s)", fn, args, strings.Join(g.recordRefs(pos, "p_", rec.Name, 0), ", ")))
	g.indent--
	g.writeLine("}")
}

// emitLsetRecord emits LSET of a record to a record of another TYPE, which copies
// the bytes. It returns false for every other LSET.
func (g *CodeGenerator) emitLsetRecord(s *ast.LsetStatement) bool {
	target := targetOr(s.Target, s.Variable)
	to, from := g.recordType(target), g.recordType(s.Value)
	if to == nil || from == nil || to == from {
		return false
	}
	pos := s.BasePos
	for _, rec := range []*ast.TypeBlockStatement{to, from} {
		if f := g.openString(rec, 0); f != "" {
			g.fail(pos, "LSET: field %s of TYPE %s has no fixed length", f, rec.Name)
			return true
		}
	}
	g.writeLine("{")
	g.indent++
	g.writeLinef("to_, from_ := %s, %s", g.emitRef(pos, target), g.emitRef(pos, s.Value))
	g.writeLinef("rt.LsetRecord([]any{%s}, []any{%s})", strings.Join(g.recordRefs(pos, "to_", to.Name, 0), ", "),
		strings.Join(g.recordRefs(pos, "from_", from.Name, 0), ", "))
	g.indent--
	g.writeLine("}")
	return true
}

// openString returns the name of a STRING field without a length in the record
// rec, or "".
func (g *CodeGenerator) openString(rec *ast.TypeBlockStatement, depth int) string {
	for _, f := range rec.Fields {
		if inner := g.typeBlock(f.TypeName); inner != nil && depth <= 32 {
			if name := g.openString(inner, depth+1); name != "" {
				return name
			}
		} else if inner == nil && f.Length == nil && g.goTypeForParamType(f.TypeName, f.Name) == "string" {
			return f.Name
		}
	}
	return ""
}

// varRef adds the declared length of a STRING * n to the address ref.
func (g *CodeGenerator) varRef(ref string, length ast.Expression) string {
	if length == nil {
		return ref
	}
	return fmt.Sprintf("rt.FixedString{Var: %s, Len: %s}", ref, g.intExpr(length))
}

// recordRefs returns the addresses of all fields of the record rec.
func (g *CodeGenerator) recordRefs(pos ast.Position, rec, typ string, depth int) []string {
	if depth > 32 {
		g.fail(pos, "TYPE %s contains itself", typ)
		return nil
	}
	var refs []string
	for _, f := range g.typeBlock(typ).Fields {
		field := rec + "." + mangleName(f.Name)
		if g.typeBlock(f.TypeName) != nil {
			refs = append(refs, g.recordRefs(pos, field, f.TypeName, depth+1)...)
		} else {
			refs = append(refs, g.varRef("&"+field, g.mainLength(f.Length)))
		}
	}
	return refs
}

// declaredType returns the type name written after AS in the declaration of a
// variable, array element or record field, and the n of STRING * n.
func (g *CodeGenerator) declaredType(v ast.Expression) (typ string, length ast.Expression) {
	switch e := v.(type) {
	case *ast.Identifier:
		return g.findDecl(mangleName(e.Name + e.TypeSuffix))
	case *ast.ArrayAccess:
		return g.findArrayDecl(e.Name + e.TypeSuffix)
	case *ast.FieldAccessExpression:
		if f := g.recordField(e); f != nil {
			return f.TypeName, g.mainLength(f.Length)
		}
	}
	return "", nil
}

// findArrayDecl finds the declaration of the array with the BASIC name.
func (g *CodeGenerator) findArrayDecl(name string) (string, ast.Expression) {
	return g.findDeclAs(mangleName(name), g.arrayName(name), true)
}

// findDecl finds the declaration of a scalar by its Go name.
func (g *CodeGenerator) findDecl(name string) (typ string, length ast.Expression) {
	return g.findDeclAs(name, name, false)
}

// findDeclAs is findDecl for a scalar or an array that the generated code calls
// goName.
func (g *CodeGenerator) findDeclAs(name, goName string, array bool) (typ string, length ast.Expression) {
	for _, p := range g.procParams {
		if p.IsArray == array && mangleName(p.Name) == name {
			return p.Type, nil
		}
	}
	body := g.procBody
	if body == nil || g.sharedVars[goName] && !g.hidden(goName) {
		body = g.program.Statements
	}
	d := g.declsOf(body)[declKey{name, array}]
	typ, length = d.ElementType, d.StringLength
	if length != nil && (g.procBody == nil || g.sharedVars[goName] && !g.hidden(goName)) {
		length = g.mainLength(length)
	}
	return typ, length
}

// declKey names a scalar or an array: X and X() are two variables.
type declKey struct {
	name  string
	array bool
}

// declsOf returns the declarations in body by Go name. The first one with an AS
// type counts. The map is made once for each body, as findDecl is called for
// every assignment.
func (g *CodeGenerator) declsOf(body []ast.Statement) map[declKey]ast.DimDecl {
	if len(body) == 0 {
		return nil
	}
	if known := g.decls[&body[0]]; known != nil {
		return known
	}
	found := make(map[declKey]ast.DimDecl)
	for _, stmt := range body {
		walkStatement(stmt, func(s ast.Statement) {
			var decls []ast.DimDecl
			var isArray []bool
			switch s := s.(type) {
			case *ast.DimStatement:
				decls = s.Declarations
			case *ast.RedimStatement:
				decls = s.Declarations
			case *ast.ScopeStatement:
				decls, isArray = s.Decls, s.IsArray
			}
			for i, d := range decls {
				array := len(d.Dimensions) > 0 || i < len(isArray) && isArray[i]
				if key := (declKey{mangleName(d.Name + d.TypeSuffix), array}); found[key].ElementType == "" {
					found[key] = d
				}
			}
		})
	}
	if g.decls == nil {
		g.decls = make(map[*ast.Statement]map[declKey]ast.DimDecl)
	}
	g.decls[&body[0]] = found
	return found
}

// typeBlock returns the TYPE definition with the given name, or nil.
func (g *CodeGenerator) typeBlock(name string) *ast.TypeBlockStatement {
	if name == "" {
		return nil
	}
	for _, stmt := range g.program.Statements {
		if t, ok := stmt.(*ast.TypeBlockStatement); ok && strings.EqualFold(t.Name, name) {
			return t
		}
	}
	return nil
}
