package codegen

import (
	"fmt"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// By-reference arguments
//
// BASIC passes variables by reference. A parameter becomes a Go pointer only if
// the procedure can store into it: with a statement, or by passing it on to a
// by-reference parameter. It becomes one too if the procedure can change the same
// variable under another name; see collectAliases. The table is made before any
// code is generated, so that declarations and calls agree.
//
// The argument must have the Go type of the parameter to be passed by address.
// Another numeric type and a STRING * n variable go through a copy, which is
// written back after the call; see wrapCall.
// ---------------------------------------------------------------------------

// collectByRef fills g.byRef for all SUBs and FUNCTIONs of the program.
func (g *CodeGenerator) collectByRef(program *ast.Program) {
	type procedure struct {
		params []ast.Parameter
		body   []ast.Statement
		own    map[string]bool // parameters that can be by reference
	}
	procs := make(map[string]*procedure)
	add := func(name string, params []ast.Parameter, body []ast.Statement) {
		p := &procedure{params, body, make(map[string]bool)}
		for _, param := range params {
			if !param.IsByVal && !param.IsArray {
				p.own[mangleName(param.Name)] = true
			}
		}
		procs[strings.ToUpper(name)] = p
	}
	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			if !s.IsForward {
				add(s.Name, s.Params, s.Body)
			}
		case *ast.FunctionDeclaration:
			if !s.IsForward {
				add(s.Name, s.Params, s.Body)
			}
		}
	}

	g.byRef = make(map[string]map[string]bool)
	for name, p := range procs {
		byRef := make(map[string]bool)
		g.byRef[name] = byRef
		walkNodes(p.body, func(n any) bool {
			for _, target := range storeTargets(n) {
				if id := rootVar(target); id != nil && p.own[mangleName(id.Name+id.TypeSuffix)] {
					byRef[mangleName(id.Name+id.TypeSuffix)] = true
				}
			}
			return true
		})
	}

	// A parameter that is passed on to a by-reference parameter is one too.
	for changed := true; changed; {
		changed = false
		for name, p := range procs {
			walkNodes(p.body, func(n any) bool {
				callee, args := callOf(n)
				target := procs[strings.ToUpper(callee)]
				if target == nil {
					return true
				}
				for i, arg := range args {
					id := rootVar(arg)
					if id == nil || i >= len(target.params) || !g.byRef[strings.ToUpper(callee)][mangleName(target.params[i].Name)] {
						continue
					}
					if own := mangleName(id.Name + id.TypeSuffix); p.own[own] && !g.byRef[name][own] {
						g.byRef[name][own] = true
						changed = true
					}
				}
				return true
			})
		}
	}
}

// collectAliases adds the parameters to g.byRef that a procedure only reads, but
// that can stand for a variable which it changes in another way: through another
// parameter, or a variable of the main program. That variable must have the type
// of the parameter, or one of them must be a field of the other. All other
// parameters stay by value, which is faster.
func (g *CodeGenerator) collectAliases(program *ast.Program) {
	g.collectChanges()
	globals := make(map[string]string) // Go types
	for _, v := range g.packageVars {
		globals[v.name] = strings.TrimLeft(v.typ, "[]") // of an element
	}
	for _, stmt := range program.Statements {
		var name string
		var params []ast.Parameter
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			if !s.IsForward {
				name, params = strings.ToUpper(s.Name), s.Params
			}
		case *ast.FunctionDeclaration:
			if !s.IsForward {
				name, params = strings.ToUpper(s.Name), s.Params
			}
		}
		byRef := g.byRef[name]
		if byRef == nil || len(params) == 0 {
			continue
		}
		// The types of the changed variables, without and with those of their fields.
		stored, inStored := make(map[string]bool), make(map[string]bool)
		store := func(goT string) {
			stored[goT] = true
			g.addTypes(inStored, goT)
		}
		for v := range g.procChanges[name] {
			store(globals[v])
		}
		for _, p := range params {
			if p.IsArray && g.procStores[name][g.arrayName(p.Name)] || byRef[mangleName(p.Name)] {
				store(g.goTypeForParamType(p.Type, p.Name))
			}
		}
		for _, p := range params {
			if p.IsArray || p.IsByVal {
				continue
			}
			goT, types := g.goTypeForParamType(p.Type, p.Name), make(map[string]bool)
			g.addTypes(types, goT)
			alias := inStored[goT]
			for t := range types {
				alias = alias || stored[t]
			}
			if alias {
				byRef[mangleName(p.Name)] = true
			}
		}
	}
}

// addTypes adds the Go type goT to types, and the types of all fields if it is a
// record.
func (g *CodeGenerator) addTypes(types map[string]bool, goT string) {
	if goT == "" || types[goT] {
		return
	}
	types[goT] = true
	if !isRecordType(goT) {
		return
	}
	for _, stmt := range g.program.Statements {
		if t, ok := stmt.(*ast.TypeBlockStatement); ok && goTypeName(t.Name) == goT {
			for _, f := range t.Fields {
				g.addTypes(types, g.goTypeForParamType(f.TypeName, f.Name))
			}
		}
	}
}

// callOf returns the name and the arguments if n can be a call. The parser
// makes an ArrayAccess of a call F(X) if it does not know F.
func callOf(n any) (name string, args []ast.Expression) {
	switch n := n.(type) {
	case *ast.FunctionCall:
		return n.Name, n.Args
	case *ast.ArrayAccess:
		return n.Name + n.TypeSuffix, n.Indices
	}
	return "", nil
}

// storeTargets returns the variables, array elements and fields that the
// statement n stores into. A statement that stores into a variable must be
// listed here.
func storeTargets(n any) []ast.Expression {
	switch s := n.(type) {
	case *ast.LetStatement:
		return []ast.Expression{s.Name}
	case *ast.FieldAssignStatement:
		return []ast.Expression{s.Object}
	case *ast.ForStatement:
		return []ast.Expression{s.Counter}
	case *ast.ReadStatement: // also INPUT and LINE INPUT
		return s.Variables
	case *ast.FileInputStatement:
		return s.Variables
	case *ast.GetStatement:
		return []ast.Expression{s.Variable}
	case *ast.FieldStatement:
		var targets []ast.Expression
		for _, f := range s.Fields {
			targets = append(targets, targetOr(f.Target, f.VarName))
		}
		return targets
	case *ast.LsetStatement:
		return []ast.Expression{targetOr(s.Target, s.Variable)}
	case *ast.RsetStatement:
		return []ast.Expression{targetOr(s.Target, s.Variable)}
	case *ast.MidAssignStatement:
		return []ast.Expression{s.Target}
	case *ast.SwapStatement:
		return []ast.Expression{s.Var1, s.Var2}
	case *ast.IncrStatement:
		return []ast.Expression{s.Variable}
	case *ast.DecrStatement:
		return []ast.Expression{s.Variable}
	}
	return nil
}

// isVariable reports whether e names a variable, an array element or a field:
// something that a procedure can change. Go can take its address.
func (g *CodeGenerator) isVariable(e ast.Expression) bool {
	switch e := e.(type) {
	case *ast.Identifier:
		if g.isResultVar(e) {
			return !g.isSelfCall(e)
		}
		name := mangleName(e.Name + e.TypeSuffix)
		if g.paramsByRef[name] {
			return true
		}
		isConst := g.constNames[name] && !g.hidden(name) || g.gosubs != nil && g.gosubs.consts[name]
		upper := strings.ToUpper(e.Name + e.TypeSuffix)
		return !isConst && !g.subFuncNames[upper] && !isBuiltinIdent(upper)
	case *ast.ArrayAccess:
		return len(e.Indices) > 0 && !g.isFuncName(e.Name+e.TypeSuffix)
	case *ast.FieldAccessExpression:
		return true
	}
	return false
}

// refCopy is a by-reference argument whose Go type differs from that of the
// parameter, or a STRING * n variable. The procedure gets the address of a copy.
type refCopy struct {
	index          int    // of the argument
	arg            string // the variable in Go
	argType, param string // Go types
	fix            string // length of a STRING * n argument
	array          bool   // with fix: a whole array, which is not copied
	element        bool   // an array element, or a field of one
	twins          []int  // indexes of earlier copies that can be of the same element
}

// addCopy adds c to copies and returns the Go argument for it. A variable that is
// passed twice has only one copy, as it is one variable for the procedure. Whether
// two arguments are the same array element is known only at run time.
func addCopy(copies []refCopy, c refCopy, arg ast.Expression) ([]refCopy, string) {
	c.element = rootVar(arg) == nil
	for _, old := range copies {
		if old.array || old.argType != c.argType || old.param != c.param || old.element != c.element {
			continue
		}
		if c.element {
			c.twins = append(c.twins, old.index)
		} else if old.arg == c.arg {
			return copies, "&" + old.name()
		}
	}
	ref := "&" + c.name()
	if len(c.twins) > 0 {
		ref = fmt.Sprintf("q%d_", c.index)
	}
	return append(copies, c), ref
}

// name returns the Go name of the copy.
func (c refCopy) name() string { return fmt.Sprintf("p%d_", c.index) }

// wrapCall returns the Go call of a SUB or FUNCTION. With copies it becomes a
// closure that writes each copy back after the call. A copy that the procedure
// did not change is not written back: the conversion can lose digits, and the
// variable can have been changed in another way, such as SHARED.
func (g *CodeGenerator) wrapCall(name string, args []string, copies []refCopy) string {
	call := fmt.Sprintf("%s(%s)", mangleName(name), strings.Join(args, ", "))
	if len(copies) == 0 {
		return call
	}
	var before, after strings.Builder
	for _, c := range copies {
		p, i := c.name(), c.index
		if c.array {
			fmt.Fprintf(&after, "; rt.FixVar(&%s, %s)", c.arg, c.fix)
			continue
		}
		fmt.Fprintf(&before, "r%d_ := &%s; %s := %s; o%d_ := %s; ", i, c.arg, p, convertNumber(c.param, c.argType, fmt.Sprintf("*r%d_", i)), i, p)
		if len(c.twins) > 0 {
			fmt.Fprintf(&before, "q%d_ := &%s; ", i, p)
			for n, twin := range c.twins {
				if n > 0 {
					before.WriteString("else ")
				}
				fmt.Fprintf(&before, "if r%d_ == r%d_ { q%d_ = &p%d_ } ", i, twin, i, twin)
			}
			before.WriteString("; ")
		}
		val := convertNumber(c.argType, c.param, p)
		if c.fix != "" {
			val = fmt.Sprintf("rt.FixStr(%s, %s)", p, c.fix)
		}
		fmt.Fprintf(&after, "; if %s != o%d_ { *r%d_ = %s }", p, i, i, val)
	}
	for _, stmt := range g.procedures() {
		if f, ok := stmt.(*ast.FunctionDeclaration); ok && strings.EqualFold(f.Name, name) {
			return fmt.Sprintf("func() %s { %sret_ := %s%s; return ret_ }()",
				g.goTypeForReturnType(f.ReturnType, f.Name), before.String(), call, after.String())
		}
	}
	return fmt.Sprintf("func() { %s%s%s }()", before.String(), call, after.String())
}

// convertNumber converts the Go value val as a BASIC assignment does: it rounds
// to an integer type, and a value that does not fit is an Overflow.
func convertNumber(to, from, val string) string {
	switch {
	case to == from:
		return val
	case to == "int16":
		return "rt.Must(rt.Cint(float64(" + val + ")))"
	case to == "int32" && from != "int16":
		return "rt.Must(rt.Clng(float64(" + val + ")))"
	}
	if to == "float32" && from == "float64" {
		return "rt.ToSingle(" + val + ")"
	}
	return to + "(" + val + ")"
}
