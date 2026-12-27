package codegen

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Array bounds
//
// A Go slice starts at 0, so an index is reduced by the lower bound of the
// dimension: that of OPTION BASE, or l in DIM A(l TO u). If l is not a constant, or not the same in every
// DIM and REDIM of the array, the generated program keeps the lower bounds in
// the variable A_lower. In a program with such an array, every array parameter
// is followed by a parameter with the lower bounds.
// ---------------------------------------------------------------------------

// arrayBounds describes the DIM and REDIM statements of one array.
type arrayBounds struct {
	lower    []int64 // lower bound of each dimension
	base     int64   // lower bound of a dimension that is not in lower: OPTION BASE
	lowerVar string  // Go variable with the lower bounds, or ""
	dynamic  bool    // ERASE frees the array instead of resetting it
}

// lowerOf returns the constant lower bound of dimension d, counted from 0.
func (b *arrayBounds) lowerOf(d int) int64 {
	if d < len(b.lower) {
		return b.lower[d]
	}
	return b.base
}

// offset returns the Go code that adds (sign "+") or subtracts ("-") the lower
// bound of dimension d, counted from 0.
func (b *arrayBounds) offset(d int, sign string) string {
	switch {
	case b.lowerVar != "":
		return fmt.Sprintf("%s%s[%d]", sign, b.lowerVar, d)
	case b.lowerOf(d) == 0:
		return ""
	case sign == "-":
		return fmt.Sprintf("%+d", -b.lowerOf(d))
	}
	return fmt.Sprintf("%+d", b.lowerOf(d))
}

// optionBase returns the lower bound of a dimension without TO.
func (g *CodeGenerator) optionBase() int {
	if g.table == nil {
		return 0
	}
	return g.table.OptionBase
}

// constsIn returns the Go names of the constants that a procedure with these
// parameters and this body sees; nil and nil stand for the main program.
func (g *CodeGenerator) constsIn(params []ast.Parameter, body []ast.Statement) map[string]bool {
	consts := make(map[string]bool)
	add := func(stmts []ast.Statement) {
		for _, stmt := range stmts {
			walkStatement(stmt, func(s ast.Statement) {
				if c, ok := s.(*ast.ConstStatement); ok {
					consts[mangleName(c.Name)] = true
				}
			})
		}
	}
	add(g.program.Statements)
	hidden := make(map[string]bool)
	for _, p := range params {
		hidden[mangleName(p.Name)] = true
	}
	g.addDimNames(body, hidden)
	for name := range hidden {
		delete(consts, name)
	}
	add(body)
	return consts
}

// isConstBound reports whether the bound e of a DIM is a constant. consts are the
// names of the constants there.
func isConstBound(e ast.Expression, consts map[string]bool) bool {
	constant := true
	walkNodes(e, func(n any) bool {
		switch n := n.(type) {
		case *ast.NumberLiteral, *ast.GroupExpr, *ast.UnaryExpr, *ast.BinaryExpr:
		case *ast.Identifier:
			constant = constant && consts[mangleName(n.Name+n.TypeSuffix)]
		default:
			constant = false
		}
		return constant
	})
	return constant
}

// collectBounds returns the bounds of the arrays in the DIM and REDIM
// statements of body for which want returns true. params are those of the
// procedure with this body; with procs, body is the program and its procedures
// count too. mixed holds arrays that can also have the implicit bounds.
func (g *CodeGenerator) collectBounds(params []ast.Parameter, body []ast.Statement, procs bool, want func(name string) bool, mixed map[string]bool) map[string]*arrayBounds {
	result := make(map[string]*arrayBounds)
	varying, dims := make(map[string]bool), make(map[string]int)
	var names []string  // in source order
	var passed []string // to a parameter that can get other bounds
	consts := g.constsIn(params, body)
	visit := func(n any) bool {
		if g.passBounds {
			g.arrayArgs(n, func(name string, p *ast.Parameter) {
				if g.isArrayRef(p) && want(g.arrayName(name)) {
					passed = append(passed, name)
				}
			})
		}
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
			name := g.declName(d)
			if len(d.Dimensions) == 0 || !want(name) || procs && g.hidden(name) {
				continue
			}
			b := g.newBounds()
			b.dynamic = redim || d.IsDynamic
			for _, r := range d.Dimensions {
				l, constant := b.base, true
				if r.Lower != nil {
					l, constant = intLiteral(r.Lower)
				}
				b.lower = append(b.lower, l)
				varying[name] = varying[name] || !constant
				b.dynamic = b.dynamic || !isConstBound(r.Lower, consts) || !isConstBound(r.Upper, consts)
			}
			dims[name] = max(dims[name], len(b.lower))
			if old := result[name]; old == nil {
				result[name] = b
				names = append(names, name)
			} else {
				old.dynamic = old.dynamic || b.dynamic
				if !slices.Equal(old.lower, b.lower) {
					varying[name] = true
				}
			}
		}
		return procs || !isProcedure(n)
	}
	for _, stmt := range body {
		outer := consts
		sc, in := g.saveScope(), g.inSubOrFunc
		// Inside a procedure, hidden tells which arrays are its own.
		enter := func(params []ast.Parameter, body []ast.Statement) {
			if !procs {
				return
			}
			g.inSubOrFunc = true
			g.procShared, g.procLocal = map[string]bool{}, map[string]bool{}
			for _, st := range body {
				if s, ok := st.(*ast.ScopeStatement); ok {
					for i := range s.Variables {
						if s.Variables[i] == "" {
							continue
						}
						switch s.Modifier {
						case "SHARED":
							g.procShared[g.scopeName(s, i)] = true
						case "LOCAL", "STATIC":
							g.procLocal[g.scopeName(s, i)] = true
						}
					}
				}
			}
			for _, p := range params {
				if p.IsArray {
					g.procLocal[g.arrayName(p.Name)] = true
				}
			}
		}
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			enter(s.Params, s.Body)
			consts = g.constsIn(s.Params, s.Body)
		case *ast.FunctionDeclaration:
			enter(s.Params, s.Body)
			consts = g.constsIn(s.Params, s.Body)
		case *ast.DefFnDeclaration:
			consts = g.constsIn(s.Params, s.Body)
		}
		walkNodes(stmt, visit)
		consts = outer
		g.restoreScope(sc)
		g.inSubOrFunc = in
	}
	for _, basic := range passed {
		name := g.arrayName(basic)
		if result[name] == nil { // no DIM
			result[name], dims[name] = g.newBounds(), 1
			if u := g.arrays[mangleName(basic)]; u != nil {
				dims[name] = max(u.dims, 1)
			}
			names = append(names, name)
		}
		varying[name] = true
	}
	for _, name := range names {
		b := result[name]
		if varying[name] || mixed[name] && slices.ContainsFunc(b.lower, func(l int64) bool { return l != b.base }) {
			b.lowerVar = name + "_lower"
			typ := fmt.Sprintf("[%d]int", dims[name])
			if g.packageVarSet[name] && !g.hidden(name) {
				g.addPackageVar(b.lowerVar, typ)
			} else {
				g.addHoistedVar(b.lowerVar, typ)
			}
		}
	}
	return result
}

// collectSharedBounds finds the bounds of the package-level arrays.
func (g *CodeGenerator) collectSharedBounds() {
	walkNodes(g.program.Statements, func(n any) bool {
		var decls []ast.DimDecl
		switch s := n.(type) {
		case *ast.DimStatement:
			decls = s.Declarations
		case *ast.ScopeStatement:
			decls = arrayDecls(s)
		case *ast.RedimStatement:
			decls = s.Declarations
		}
		for _, d := range decls {
			for _, r := range d.Dimensions {
				if r.Lower != nil {
					l, constant := intLiteral(r.Lower)
					g.passBounds = g.passBounds || !constant || l != int64(g.optionBase())
				}
			}
		}
		return true
	})
	implicit := make(map[string]bool)
	for _, a := range g.autoArrays {
		implicit[a.name] = true
	}
	g.sharedBounds = g.collectBounds(nil, g.program.Statements, true, func(name string) bool { return g.packageVarSet[name] }, implicit)
}

// collectLocalBounds finds the bounds of the other arrays of a Go function.
func (g *CodeGenerator) collectLocalBounds(params []ast.Parameter, body []ast.Statement) {
	fromCaller := make(map[string]bool)
	for i, p := range params {
		if name := g.arrayName(p.Name); p.IsArray {
			a := g.arrayParams[&params[i]]
			fromCaller[name] = a != nil && a.dynamic
			if g.passBounds {
				lowerVar := name + "_lower"
				g.declared[lowerVar], g.hoistedSet[lowerVar] = true, true
				g.hoistedTypes[lowerVar] = fmt.Sprintf("[%d]int", g.arrayDimsOf(name))
			}
		}
	}
	g.localBounds = g.collectBounds(params, body, false, func(name string) bool {
		_, param := fromCaller[name]
		return param || !g.packageVarSet[name] || g.hidden(name)
	}, nil)
	for name, dynamic := range fromCaller {
		if g.localBounds[name] == nil {
			g.localBounds[name] = g.newBounds()
		}
		g.localBounds[name].dynamic = dynamic
		if g.passBounds {
			g.localBounds[name].lowerVar = name + "_lower"
		}
	}
}

// boundsOf returns the bounds of the array with the Go name.
func (g *CodeGenerator) boundsOf(name string) *arrayBounds {
	if b := g.localBounds[name]; b != nil {
		return b
	}
	if b := g.sharedBounds[name]; b != nil && !g.hidden(name) {
		return b
	}
	return g.newBounds()
}

// newBounds returns the bounds of an array without a lower bound.
func (g *CodeGenerator) newBounds() *arrayBounds {
	return &arrayBounds{base: int64(g.optionBase())}
}

// indexCode returns the Go index, such as [int(I)][int(J)-5], of an element of
// the array with the Go name.
func (g *CodeGenerator) indexCode(name string, indices []ast.Expression) string {
	b := g.boundsOf(name)
	var out strings.Builder
	for d, idx := range indices {
		fmt.Fprintf(&out, "[%s]", g.dimIndex(b, d, idx))
	}
	return out.String()
}

// dimIndex returns the Go index for the subscript idx of dimension d.
func (g *CodeGenerator) dimIndex(b *arrayBounds, d int, idx ast.Expression) string {
	code, lower := g.value(idx), int64(0)
	if !isIntType(g.goTypeForExpr(idx)) || onlyLiterals(idx) { // Go checks the range of the others
		code = g.wholeNumber(idx, code)
	}
	if b.lowerVar == "" {
		lower = b.lowerOf(d)
	}
	if n, whole := intLiteral(idx); onlyLiterals(idx) && (!whole || n < lower) && !strings.HasPrefix(code, "rt.") {
		// Go rejects a negative constant index; BASIC reports it at run time.
		code = "rt.ToInt32(float64(" + code + "))"
	}
	return fmt.Sprintf("int(%s)%s", code, b.offset(d, "-"))
}

// isBoundsFunc reports whether name is LBOUND or UBOUND, whose first argument
// is an array, also without parentheses.
func isBoundsFunc(name string) bool {
	return strings.EqualFold(name, "LBOUND") || strings.EqualFold(name, "UBOUND")
}

// hasCall reports whether e calls a function: its value can be different each time.
func (g *CodeGenerator) hasCall(e any) (found bool) {
	walkNodes(e, func(n any) bool {
		proc, _ := g.calledProc(n)
		_, call := n.(*ast.FunctionCall)
		id, isName := n.(*ast.Identifier)
		found = found || proc != "" || call || isName && isBuiltinIdent(strings.ToUpper(id.Name+id.TypeSuffix))
		return !found
	})
	return found
}

// dimUppers returns the Go code of the upper bounds in a DIM or REDIM of the
// array name, and stores its lower bounds if they are variable. The caller must
// call done after it has created the array.
func (g *CodeGenerator) dimUppers(name string, d ast.DimDecl) (uppers []string, done func()) {
	b, done := g.boundsOf(name), func() {}
	usesBounds, calls := false, g.hasCall(d.Dimensions)
	lowers := make([]string, len(d.Dimensions))
	for i, r := range d.Dimensions {
		uppers = append(uppers, g.wholeNumber(r.Upper, g.value(r.Upper)))
		lowers[i] = fmt.Sprint(g.optionBase())
		if r.Lower != nil {
			lowers[i] = g.bitOperand(r.Lower, g.value(r.Lower))
		}
		walkNodes(r.Upper, func(n any) bool {
			fc, ok := n.(*ast.FunctionCall)
			usesBounds = usesBounds || ok && isBoundsFunc(fc.Name)
			return true
		})
	}
	if (usesBounds && g.declared[name] || calls) && (len(uppers) > 1 || b.lowerVar != "") {
		// REDIM A(1 TO UBOUND(A) + 1) needs the old bounds, and a call must run once.
		if !g.declared[name] {
			g.writeLinef("var %s %s%s", name, strings.Repeat("[]", len(uppers)), g.declElemType(d))
			g.declared[name] = true
		}
		g.writeLine("{")
		g.indent++
		var bounds []string
		for i := range uppers {
			bounds = append(bounds, lowers[i], "int("+uppers[i]+")")
			lowers[i], uppers[i] = fmt.Sprintf("bounds_[%d]", 2*i), fmt.Sprintf("bounds_[%d]", 2*i+1)
		}
		g.writeLinef("bounds_ := [...]int{%s}", strings.Join(bounds, ", "))
		done = func() {
			g.indent--
			g.writeLine("}")
		}
	}
	if b.lowerVar != "" {
		target := b.lowerVar
		if g.arrayPtrs[name] {
			target = "*" + target
		}
		g.writeLinef("%s = %s{%s}", target, g.varType(b.lowerVar), strings.Join(lowers, ", "))
	}
	return uppers, done
}

// emitBoundsCall returns the Go code of LBOUND or UBOUND.
func (g *CodeGenerator) emitBoundsCall(fc *ast.FunctionCall) string {
	pos, fn := fc.Pos(), strings.ToUpper(fc.Name)
	array := ""
	if len(fc.Args) == 1 || len(fc.Args) == 2 {
		array = wholeArray(fc.Args[0])
	}
	if array == "" {
		g.fail(pos, "%s requires the name of an array", fn)
		return "0"
	}
	name := g.useArray(array, 0)
	b := g.boundsOf(name)
	dims := g.arrayDimsOf(name)
	if dims == 0 {
		g.fail(fc.Pos(), "%s: %s is no array", fn, array)
		return "0"
	}
	results := make([]string, dims)
	for d := range results {
		if fn == "UBOUND" {
			results[d] = fmt.Sprintf("(len(%s%s)-1%s)", g.arrayRef(name), strings.Repeat("[0]", d), b.offset(d, "+"))
			continue
		}
		switch {
		case b.lowerVar != "":
			results[d] = fmt.Sprintf("%s[%d]", b.lowerVar, d)
		default:
			results[d] = fmt.Sprintf("int(%d)", b.lowerOf(d))
		}
	}
	if len(fc.Args) == 1 {
		return results[0]
	}
	if d, ok := intLiteral(fc.Args[1]); ok {
		if d < 1 || d > int64(dims) {
			g.fail(pos, "%s: array %s has no dimension %d", fn, array, d)
			return "0"
		}
		return results[d-1]
	}
	return fmt.Sprintf("[]int{%s}[%s-1]", strings.Join(results, ", "), g.bitOperand(fc.Args[1], g.emitExpr(fc.Args[1])))
}

// wholeArray returns the BASIC name in A or A(), or "".
func wholeArray(e ast.Expression) string {
	switch e := e.(type) {
	case *ast.Identifier:
		return e.Name + e.TypeSuffix
	case *ast.ArrayAccess:
		if len(e.Indices) == 0 {
			return e.Name + e.TypeSuffix
		}
	}
	return ""
}

// checkArrayArg reports an array argument whose elements have another type than
// those of the parameter p. BASIC passes an array only by reference.
func (g *CodeGenerator) checkArrayArg(arg ast.Expression, name string, p ast.Parameter) {
	if g.arrayElemType(name) != g.goTypeForParamType(p.Type, p.Name) {
		g.fail(arg.Pos(), "type mismatch: the array %s has another type than the parameter %s", name, p.Name)
	}
}

// arrayDimsOf returns the number of dimensions of the array with the Go name.
func (g *CodeGenerator) arrayDimsOf(name string) int {
	typ := g.varType(name)
	return (len(typ) - len(strings.TrimLeft(typ, "[]"))) / 2
}

// lowerArg returns the Go argument with the lower bounds of the array argument
// with the Go name, or "" if the program needs none.
func (g *CodeGenerator) lowerArg(name string) string {
	if !g.passBounds {
		return ""
	}
	b, dims := g.boundsOf(name), g.arrayDimsOf(name)
	if b.lowerVar != "" && g.arrayPtrs[name] {
		return ", (*" + b.lowerVar + ")"
	}
	if b.lowerVar != "" {
		return ", " + b.lowerVar
	}
	lower := make([]string, dims)
	for d := range lower {
		lower[d] = fmt.Sprint(b.lowerOf(d))
	}
	return fmt.Sprintf(", [%d]int{%s}", dims, strings.Join(lower, ", "))
}

// ---------------------------------------------------------------------------
// ERASE and CLEAR
// ---------------------------------------------------------------------------

// emitResetArray emits ERASE for the array with the Go name: a static array
// gets its initial values, a dynamic one is freed until the next REDIM.
func (g *CodeGenerator) emitResetArray(name, comment string) {
	dims, dynamic := g.arrayDimsOf(name), g.boundsOf(name).dynamic
	name = g.arrayRef(name)
	if dynamic {
		g.writeLinef("%s = nil // %s", name, comment)
		return
	}
	loops, inner := "", name
	for d := 1; d < dims; d++ {
		loops += fmt.Sprintf("for _, a%d_ := range %s { ", d, inner)
		inner = fmt.Sprintf("a%d_", d)
	}
	g.writeLinef("%sclear(%s)%s // %s", loops, inner, strings.Repeat(" }", max(dims-1, 0)), comment)
}

// clearMark stands for the code of CLEAR until all variables are known.
const clearMark = "\x00CLEAR\n"

// bodyCode returns the code in g.buf with the code of its CLEAR statements.
func (g *CodeGenerator) bodyCode() []byte {
	code := g.buf.Bytes()
	if !bytes.Contains(code, []byte(clearMark)) {
		return code
	}
	saved, savedIndent := g.buf, g.indent
	defer func() { g.buf, g.indent = saved, savedIndent }()
	g.buf, g.indent = bytes.Buffer{}, 1
	g.writeLine("// CLEAR")
	for _, v := range slices.Concat(g.hoistedVars, g.packageVars) {
		switch {
		case g.constNames[v.name] && g.packageVarSet[v.name] && !g.hidden(v.name):
		case strings.HasPrefix(v.typ, "[]"):
			g.emitResetArray(v.name, "CLEAR")
		case strings.HasPrefix(v.typ, "["): // lower bounds
		case v.typ == "string" || numericWidth(v.typ) >= 0:
			g.writeLinef("%s = %s", v.name, zeroValueForType(v.typ))
		default:
			g.writeLinef("%s = %s{}", v.name, v.typ)
		}
	}
	return bytes.ReplaceAll(code, []byte(clearMark), g.buf.Bytes())
}
