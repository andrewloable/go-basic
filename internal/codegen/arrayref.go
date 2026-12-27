package codegen

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Array parameters
//
// An array parameter is a Go slice, so the procedure shares the elements with
// its caller. That is not enough for REDIM and for ERASE of a dynamic array:
// they replace the slice. A parameter with such a statement, or passed on to
// such a parameter, is a pointer in Go:
//
//	func S(B_ref *[]float32) {
//		(*B_ref) = make([]float32, 10)
//
// arrayRef returns the code for such an array. So all names of one array see a
// REDIM at once.
// ---------------------------------------------------------------------------

// arrayParam describes an array parameter of a SUB, FUNCTION or DEF FN.
type arrayParam struct {
	ref     bool // a pointer in Go
	dynamic bool // ERASE frees the array: every caller passes a dynamic one
	dims    int  // number of dimensions; 0 if unknown
}

// isArrayRef reports whether p is an array parameter that is a Go pointer.
func (g *CodeGenerator) isArrayRef(p *ast.Parameter) bool {
	a := g.arrayParams[p]
	return a != nil && a.ref
}

// collectArrayParams fills g.arrayParams and g.paramsOf.
func (g *CodeGenerator) collectArrayParams(program *ast.Program) {
	g.arrayParams = make(map[*ast.Parameter]*arrayParam)
	g.paramsOf = make(map[string][]ast.Parameter)

	type scope struct {
		params []ast.Parameter
		body   []ast.Statement
	}
	scopes := []scope{{nil, program.Statements}}
	for _, stmt := range program.Statements {
		name, s := "", scope{}
		switch d := stmt.(type) {
		case *ast.SubDeclaration:
			if !d.IsForward {
				name, s = d.Name, scope{d.Params, d.Body}
			}
		case *ast.FunctionDeclaration:
			if !d.IsForward {
				name, s = d.Name, scope{d.Params, d.Body}
			}
		case *ast.DefFnDeclaration:
			name, s = d.Name, scope{d.Params, d.Body}
			if d.SingleLineExpr != nil {
				// Only a call in the expression matters here.
				s.body = []ast.Statement{&ast.PrintStatement{Expressions: []ast.Expression{d.SingleLineExpr}}}
			}
		}
		if name != "" {
			g.paramsOf[strings.ToUpper(name)] = s.params
			scopes = append(scopes, s)
		}
	}

	// own returns the array parameter of s with the Go name, or nil.
	own := func(s scope, name string) *arrayParam {
		for i := range s.params {
			if p := &s.params[i]; p.IsArray && g.arrayName(p.Name) == name {
				return g.arrayParams[p]
			}
		}
		return nil
	}

	erased := make(map[*arrayParam]bool)
	for _, s := range scopes[1:] {
		for i := range s.params {
			if p := &s.params[i]; p.IsArray {
				g.arrayParams[p] = &arrayParam{dynamic: true, dims: bodyDims(*p, s.body)}
			}
		}
		walkNodes(s.body, func(n any) bool {
			switch n := n.(type) {
			case *ast.RedimStatement:
				for _, d := range n.Declarations {
					if a := own(s, g.declName(d)); a != nil && len(d.Dimensions) > 0 {
						a.ref = true
						if a.dims == 0 {
							a.dims = len(d.Dimensions)
						}
					}
				}
			case *ast.EraseStatement:
				for _, name := range n.Names {
					if a := own(s, g.arrayName(name)); a != nil {
						erased[a] = true
					}
				}
			}
			return true
		})
	}

	// passing is an array argument: a parameter of the caller, or another array
	// with these properties.
	type passing struct {
		from, to *arrayParam
		name     string // in Go
	}
	var passings []passing
	for _, s := range scopes {
		walkNodes(s.body, func(n any) bool {
			g.arrayArgs(n, func(name string, p *ast.Parameter) {
				from := own(s, g.arrayName(name))
				if from == nil {
					from = g.passedArray(name, s.params, s.body)
				}
				passings = append(passings, passing{from, g.arrayParams[p], g.arrayName(name)})
			})
			return !isProcedure(n)
		})
	}

	redimmed := make(map[*arrayParam]bool)
	for _, a := range g.arrayParams {
		redimmed[a] = a.ref
	}
	for changed := true; changed; {
		changed = false
		for _, p := range passings {
			if p.to.dynamic && !p.from.dynamic && !redimmed[p.to] {
				p.to.dynamic, changed = false, true
			}
			if p.from.dims == 0 && p.to.dims > 0 {
				p.from.dims, changed = p.to.dims, true
			}
			if p.to.dims == 0 && p.from.dims > 0 {
				p.to.dims, changed = p.from.dims, true
			}
		}
	}
	// Only LBOUND and UBOUND can tell the dimensions of the rest, and parameters that
	// are passed on to each other need the same number.
	unknown := make(map[*arrayParam]bool)
	for _, s := range scopes[1:] {
		for i := range s.params {
			if p := &s.params[i]; p.IsArray && g.arrayParams[p].dims == 0 {
				g.arrayParams[p].dims = boundsDims(*p, s.body)
				unknown[g.arrayParams[p]] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, p := range passings {
			if (unknown[p.from] || p.from.dims == 0) && unknown[p.to] && p.from.dims != p.to.dims {
				unknown[p.from] = true
				p.from.dims = max(p.from.dims, p.to.dims)
				p.to.dims, changed = p.from.dims, true
			}
		}
	}
	for a := range erased {
		a.ref = a.ref || a.dynamic
	}
	// A procedure can also replace the array under its name in the main program.
	replaced := make(map[string]bool)
	redimmedAs := make(map[string]bool)
	for _, s := range scopes[1:] {
		walkNodes(s.body, func(n any) bool {
			switch n := n.(type) {
			case *ast.RedimStatement:
				for _, d := range n.Declarations {
					redimmedAs[g.declName(d)] = true
				}
			case *ast.EraseStatement:
				for _, name := range n.Names {
					replaced[g.arrayName(name)] = true
				}
			}
			return true
		})
	}
	shared := make(map[*arrayParam]bool) // parameters that can be such an array
	for changed := true; changed; {
		changed = false
		for _, p := range passings {
			if !shared[p.to] && (shared[p.from] || redimmedAs[p.name] || p.from.dynamic && replaced[p.name]) {
				shared[p.to], p.to.ref, changed = true, true, true
			}
			if p.to.ref && !p.from.ref {
				p.from.ref, changed = true, true
			}
			if p.to.ref && !redimmedAs[p.name] { // replaced under the name of the parameter
				redimmedAs[p.name], changed = true, true
			}
		}
	}
}

// arrayArgs calls visit with the BASIC name of each whole array that is an
// argument in n, if n is a call, and with the parameter that it is passed to.
func (g *CodeGenerator) arrayArgs(n any, visit func(name string, p *ast.Parameter)) {
	callee, args := callOf(n)
	params := g.paramsOf[strings.ToUpper(callee)]
	for i := range min(len(args), len(params)) {
		if name := wholeArray(args[i]); name != "" && params[i].IsArray {
			visit(name, &params[i])
		}
	}
}

// passedArray describes the array with the BASIC name that a procedure or the
// main program with this body passes on. It is not a parameter.
func (g *CodeGenerator) passedArray(name string, params []ast.Parameter, body []ast.Statement) *arrayParam {
	a, goName := &arrayParam{}, g.arrayName(name)
	consts := g.constsIn(params, body)
	for _, stmts := range [][]ast.Statement{body, g.program.Statements} {
		walkNodes(stmts, func(n any) bool {
			var decls []ast.DimDecl
			redim := false
			switch s := n.(type) {
			case *ast.DimStatement:
				decls = s.Declarations
			case *ast.ScopeStatement:
				decls = arrayDecls(s)
			case *ast.RedimStatement:
				decls, redim = s.Declarations, true
			}
			for _, d := range decls {
				if len(d.Dimensions) == 0 || g.declName(d) != goName {
					continue
				}
				a.dims = len(d.Dimensions)
				a.dynamic = a.dynamic || redim || d.IsDynamic
				for _, r := range d.Dimensions {
					a.dynamic = a.dynamic || !isConstBound(r.Lower, consts) || !isConstBound(r.Upper, consts)
				}
			}
			return !isProcedure(n)
		})
		if a.dims > 0 {
			return a
		}
		consts = g.constsIn(nil, nil)
	}
	if u := g.arrays[mangleName(name)]; u != nil {
		a.dims = u.dims
	}
	return a
}
