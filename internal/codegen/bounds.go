package codegen

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Array bounds
//
// A Go slice starts at 0. For DIM A(n) the index is used as it is, also with
// OPTION BASE 1: element 0 is then allocated but not used. For DIM A(l TO u)
// the index is reduced by l. If l is not a constant, or not the same in every
// DIM and REDIM of the array, the generated program keeps the lower bounds in
// the variable A_lower. In a program with such an array, every array parameter
// is followed by a parameter with the lower bounds.
// ---------------------------------------------------------------------------

// arrayBounds describes the DIM and REDIM statements of one array.
type arrayBounds struct {
	lower    []int64 // offset of each dimension; 0 without TO
	explicit []bool  // the dimension has a lower bound
	lowerVar string  // Go variable with the lower bounds, or ""
	dynamic  bool    // ERASE frees the array instead of resetting it
}

// hasLower reports whether an index of the array differs from the Go index.
func (b *arrayBounds) hasLower() bool {
	return b.lowerVar != "" || slices.ContainsFunc(b.lower, func(l int64) bool { return l != 0 })
}

// offset returns the Go code that adds (sign "+") or subtracts ("-") the lower
// bound of dimension d, counted from 0.
func (b *arrayBounds) offset(d int, sign string) string {
	switch {
	case b.lowerVar != "":
		return fmt.Sprintf("%s%s[%d]", sign, b.lowerVar, d)
	case d >= len(b.lower) || b.lower[d] == 0:
		return ""
	case sign == "-":
		return fmt.Sprintf("%+d", -b.lower[d])
	}
	return fmt.Sprintf("%+d", b.lower[d])
}

// optionBase returns the lower bound of a dimension without TO.
func (g *CodeGenerator) optionBase() int {
	if g.table == nil {
		return 0
	}
	return g.table.OptionBase
}

// isConstName reports whether the Go name belongs to a CONST.
func (g *CodeGenerator) isConstName(name string) bool {
	found := false
	walkNodes(g.program.Statements, func(n any) bool {
		if c, ok := n.(*ast.ConstStatement); ok && mangleName(c.Name) == name {
			found = true
		}
		return !found
	})
	return found
}

// isConstBound reports whether the bound e of a DIM is a constant.
func (g *CodeGenerator) isConstBound(e ast.Expression) bool {
	constant := true
	walkNodes(e, func(n any) bool {
		switch n := n.(type) {
		case *ast.NumberLiteral, *ast.GroupExpr, *ast.UnaryExpr, *ast.BinaryExpr:
		case *ast.Identifier:
			constant = constant && g.isConstName(mangleName(n.Name+n.TypeSuffix))
		default:
			constant = false
		}
		return constant
	})
	return constant
}

// collectBounds returns the bounds of the arrays in the DIM and REDIM
// statements of body for which want returns true. mixed holds arrays that can
// also have the implicit bounds.
func (g *CodeGenerator) collectBounds(body []ast.Statement, procs bool, want func(name string) bool, mixed map[string]bool) map[string]*arrayBounds {
	result := make(map[string]*arrayBounds)
	varying, dims := make(map[string]bool), make(map[string]int)
	var names []string  // in source order
	var passed []string // to a parameter that can get other bounds
	walkNodes(body, func(n any) bool {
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
			if len(d.Dimensions) == 0 || !want(name) {
				continue
			}
			b := &arrayBounds{dynamic: redim || d.IsDynamic}
			for _, r := range d.Dimensions {
				l, constant := int64(0), true
				if g.passBounds {
					l = int64(g.optionBase()) // LBOUND in a SUB returns the offset
				}
				if r.Lower != nil {
					l, constant = intLiteral(r.Lower)
				}
				b.lower = append(b.lower, l)
				b.explicit = append(b.explicit, r.Lower != nil)
				varying[name] = varying[name] || !constant
				b.dynamic = b.dynamic || !g.isConstBound(r.Lower) || !g.isConstBound(r.Upper)
			}
			dims[name] = max(dims[name], len(b.lower))
			if old := result[name]; old == nil {
				result[name] = b
				names = append(names, name)
			} else {
				old.dynamic = old.dynamic || b.dynamic
				if !slices.Equal(old.lower, b.lower) || !slices.Equal(old.explicit, b.explicit) {
					varying[name] = true
				}
			}
		}
		return procs || !isProcedure(n)
	})
	for _, basic := range passed {
		name := g.arrayName(basic)
		if result[name] == nil { // no DIM
			result[name], dims[name] = &arrayBounds{}, 1
			if u := g.arrays[mangleName(basic)]; u != nil {
				dims[name] = max(u.dims, 1)
			}
			names = append(names, name)
		}
		varying[name] = true
	}
	for _, name := range names {
		b := result[name]
		if varying[name] || mixed[name] && b.hasLower() {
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
					// With OPTION BASE 1, 0 TO n also differs from the other arrays.
					g.passBounds = g.passBounds || !constant || l != 0 || g.optionBase() != 0
				}
			}
		}
		return true
	})
	implicit := make(map[string]bool)
	for _, a := range g.autoArrays {
		implicit[a.name] = true
	}
	g.sharedBounds = g.collectBounds(g.program.Statements, true, func(name string) bool { return g.packageVarSet[name] }, implicit)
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
	g.localBounds = g.collectBounds(body, false, func(name string) bool {
		_, param := fromCaller[name]
		return param || !g.packageVarSet[name] || g.hidden(name)
	}, nil)
	for name, dynamic := range fromCaller {
		if g.localBounds[name] == nil {
			g.localBounds[name] = &arrayBounds{}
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
	return &arrayBounds{}
}

// indexCode returns the Go index, such as [int(I)][int(J)-5], of an element of
// the array with the Go name.
func (g *CodeGenerator) indexCode(name string, indices []ast.Expression) string {
	b := g.boundsOf(name)
	var out strings.Builder
	for d, idx := range indices {
		code, lower := g.wholeNumber(idx, g.emitExpr(idx)), int64(0)
		if d < len(b.lower) && b.lowerVar == "" {
			lower = b.lower[d]
		}
		if n, whole := intLiteral(idx); onlyLiterals(idx) && (!whole || n < lower) && !strings.HasPrefix(code, "rt.") {
			// Go rejects a negative constant index; BASIC reports it at run time.
			code = "rt.ToInt32(float64(" + code + "))"
		}
		fmt.Fprintf(&out, "[int(%s)%s]", code, b.offset(d, "-"))
	}
	return out.String()
}

// isBoundsFunc reports whether name is LBOUND or UBOUND, whose first argument
// is an array, also without parentheses.
func isBoundsFunc(name string) bool {
	return strings.EqualFold(name, "LBOUND") || strings.EqualFold(name, "UBOUND")
}

// dimUppers returns the Go code of the upper bounds in a DIM or REDIM of the
// array name, and stores its lower bounds if they are variable. The caller must
// call done after it has created the array.
func (g *CodeGenerator) dimUppers(name string, d ast.DimDecl) (uppers []string, done func()) {
	b, done := g.boundsOf(name), func() {}
	usesBounds := false
	lowers := make([]string, len(d.Dimensions))
	for i, r := range d.Dimensions {
		uppers = append(uppers, g.wholeNumber(r.Upper, g.emitExpr(r.Upper)))
		lowers[i] = fmt.Sprint(g.optionBase())
		if r.Lower != nil {
			lowers[i] = g.bitOperand(r.Lower, g.emitExpr(r.Lower))
		}
		walkNodes(r.Upper, func(n any) bool {
			fc, ok := n.(*ast.FunctionCall)
			usesBounds = usesBounds || ok && isBoundsFunc(fc.Name)
			return true
		})
	}
	if usesBounds && g.declared[name] && (len(uppers) > 1 || b.lowerVar != "") {
		// REDIM A(1 TO UBOUND(A) + 1) needs the old bounds.
		g.writeLine("{")
		g.indent++
		g.writeLinef("upper_ := [...]int{int(%s)}", strings.Join(uppers, "), int("))
		for i := range uppers {
			uppers[i] = fmt.Sprintf("upper_[%d]", i)
		}
		done = func() {
			g.indent--
			g.writeLine("}")
		}
	}
	if b.lowerVar != "" {
		g.writeLinef("%s = %s{%s}", b.lowerVar, g.varType(b.lowerVar), strings.Join(lowers, ", "))
	}
	return uppers, done
}

// emitBoundsCall returns the Go code of LBOUND or UBOUND.
func (g *CodeGenerator) emitBoundsCall(fc *ast.FunctionCall) string {
	line, fn := fc.Pos().Line, strings.ToUpper(fc.Name)
	array := ""
	if len(fc.Args) == 1 || len(fc.Args) == 2 {
		array = wholeArray(fc.Args[0])
	}
	if array == "" {
		g.fail(line, "%s requires the name of an array", fn)
		return "0"
	}
	name := g.useArray(array, 0)
	b := g.boundsOf(name)
	dims := g.arrayDimsOf(name)
	results := make([]string, dims)
	for d := range results {
		if fn == "UBOUND" {
			results[d] = fmt.Sprintf("(len(%s%s)-1%s)", name, strings.Repeat("[0]", d), b.offset(d, "+"))
			continue
		}
		switch {
		case b.lowerVar != "":
			results[d] = fmt.Sprintf("%s[%d]", b.lowerVar, d)
		case d < len(b.explicit) && b.explicit[d]:
			results[d] = fmt.Sprintf("int(%d)", b.lower[d])
		default:
			results[d] = fmt.Sprintf("int(%d)", g.optionBase())
		}
	}
	if len(fc.Args) == 1 {
		return results[0]
	}
	if d, ok := intLiteral(fc.Args[1]); ok {
		if d < 1 || d > int64(dims) {
			g.fail(line, "%s: array %s has no dimension %d", fn, array, d)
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
		g.fail(arg.Pos().Line, "type mismatch: the array %s has another type than the parameter %s", name, p.Name)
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
	if b.lowerVar != "" {
		return ", " + b.lowerVar
	}
	lower := make([]string, dims)
	for d := range lower {
		lower[d] = "0"
		if d < len(b.lower) {
			lower[d] = fmt.Sprint(b.lower[d])
		}
	}
	return fmt.Sprintf(", [%d]int{%s}", dims, strings.Join(lower, ", "))
}

// ---------------------------------------------------------------------------
// ERASE and CLEAR
// ---------------------------------------------------------------------------

// emitResetArray emits ERASE for the array with the Go name: a static array
// gets its initial values, a dynamic one is freed until the next REDIM.
func (g *CodeGenerator) emitResetArray(name, comment string) {
	if g.boundsOf(name).dynamic {
		g.writeLinef("%s = nil // %s", name, comment)
		return
	}
	dims := g.arrayDimsOf(name)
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
		case g.isConstName(v.name):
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
