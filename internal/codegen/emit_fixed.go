package codegen

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// STRING * n variables and fields
//
// They are Go strings that always have n characters: every statement that stores
// a string goes through fixValue, and a declaration fills the variable with
// blanks. A procedure gets a copy of such a variable as a normal STRING
// parameter; see wrapCall. The Go type of a
// TYPE with such fields has the method fix_, which fills them.
// ---------------------------------------------------------------------------

// fixValue returns the Go string val as it is stored in target.
func (g *CodeGenerator) fixValue(target ast.Expression, val string) string {
	if length := g.fixedLength(target); length != nil {
		return fmt.Sprintf("rt.FixStr(%s, %s)", val, g.intExpr(length))
	}
	return val
}

// fixedLength returns the n of a STRING * n variable, array element or field,
// else nil.
func (g *CodeGenerator) fixedLength(v ast.Expression) ast.Expression {
	switch v.(type) {
	case *ast.Identifier, *ast.ArrayAccess, *ast.FieldAccessExpression:
		_, length := g.declaredType(v)
		return length
	}
	return nil
}

// goExpression is a BASIC expression whose Go code, an int, is known already.
type goExpression struct {
	ast.Expression
	code string
}

// lengthName returns the Go variable for g.lengths[i].
func lengthName(i int) string { return fmt.Sprintf("strlen%d_", i) }

// mainLength returns the n of a STRING * n that is declared in the main program,
// for use anywhere. A procedure can have another variable or constant with the
// name of the constant in it, so the main program calculates the length once.
func (g *CodeGenerator) mainLength(length ast.Expression) ast.Expression {
	if _, ok := length.(*ast.NumberLiteral); ok || length == nil {
		return length
	}
	i := slices.Index(g.lengths, length)
	if i < 0 {
		i = len(g.lengths)
		g.lengths = append(g.lengths, length)
	}
	return &goExpression{length, lengthName(i)}
}

// emitFixVar emits the code that gives the variable or array ref its length.
func (g *CodeGenerator) emitFixVar(ref string, length ast.Expression) {
	g.writeLinef("rt.FixVar(%s, %s)", ref, g.intExpr(length))
}

// hasFixedFields reports whether the TYPE has a STRING * n field, also in a record
// in it.
func (g *CodeGenerator) hasFixedFields(typ string, depth int) bool {
	block := g.typeBlock(typ)
	if block == nil || depth > 32 { // recordSize reports a TYPE that contains itself
		return false
	}
	for _, f := range block.Fields {
		if f.Length != nil || g.hasFixedFields(f.TypeName, depth+1) {
			return true
		}
	}
	return false
}

// emitFixMethod emits the method fix_ of a TYPE with STRING * n fields.
func (g *CodeGenerator) emitFixMethod(s *ast.TypeBlockStatement) {
	if !g.hasFixedFields(s.Name, 0) {
		return
	}
	g.funcWriteLinef(0, "func (r_ *%s) fix_() {", goTypeName(s.Name))
	for _, f := range s.Fields {
		if f.Length != nil {
			g.funcWriteLinef(1, "rt.FixVar(&r_.%s, %s)", mangleName(f.Name), g.intExpr(g.mainLength(f.Length)))
		} else if g.hasFixedFields(f.TypeName, 0) {
			g.funcWriteLinef(1, "r_.%s.fix_()", mangleName(f.Name))
		}
	}
	g.funcWriteLine(0, "}\n")
}

// fixDecl fills the variable or array of a declaration with blanks. A variable
// that has a value already keeps it.
func (g *CodeGenerator) fixDecl(name string, d ast.DimDecl) {
	g.fixNew(name, d.ElementType, d.StringLength, len(d.Dimensions))
}

// fixNew is fixDecl for the Go name of a variable, the type and the length in its
// declaration, and its number of dimensions.
func (g *CodeGenerator) fixNew(name, typ string, length ast.Expression, dims int) {
	name = g.arrayRef(name)
	if length != nil {
		g.emitFixVar("&"+name, length)
	} else if g.hasFixedFields(typ, 0) {
		loops, element := "", name
		for d := range dims {
			loops += fmt.Sprintf("for i%d_ := range %s { ", d, element)
			element += fmt.Sprintf("[i%d_]", d)
		}
		g.writeLinef("%s%s.fix_()%s", loops, element, strings.Repeat(" }", dims))
	}
}

// fixScope is fixDecl for the variables without bounds in STATIC, SHARED, LOCAL
// or COMMON.
func (g *CodeGenerator) fixScope(s *ast.ScopeStatement) {
	for i, d := range s.Decls {
		if len(d.Dimensions) == 0 && !g.scopeIsArray(s, i) {
			g.fixDecl(g.declName(d), d)
		}
	}
}

// fixAfterClear fills the variables again that CLEAR has made empty.
func (g *CodeGenerator) fixAfterClear() {
	fix := func(stmts []ast.Statement, all bool) {
		for _, stmt := range stmts {
			walkStatement(stmt, func(s ast.Statement) {
				var decls []ast.DimDecl
				switch s := s.(type) {
				case *ast.DimStatement:
					decls = s.Declarations
				case *ast.RedimStatement:
					decls = s.Declarations
				}
				for _, d := range decls {
					if name := g.declName(d); all || g.sharedVars[name] && !g.hidden(name) {
						if !all {
							d.StringLength = g.mainLength(d.StringLength)
						}
						g.fixDecl(name, d)
					}
				}
			})
		}
	}
	fix(g.program.Statements, g.procBody == nil)
	fix(g.procBody, true)
}
