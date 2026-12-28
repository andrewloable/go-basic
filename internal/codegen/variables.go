package codegen

import (
	"bytes"
	"reflect"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Variables
//
// BASIC variables need no declaration. The generator declares a variable when
// it emits its first use: use() and useArray() add it to hoistedVars, which are
// written to the top of the Go function after its body was generated.
// collectMainVariables still runs first, so that the type in a DIM is known
// before the first use.
//
// In BASIC, A and A(1) are different variables. In a program that has both, the
// Go name of the array gets the suffix _arr.
// ---------------------------------------------------------------------------

// arrayUse describes an array: its number of dimensions and element type.
type arrayUse struct {
	dims     int
	elem     string
	declared bool // has a DIM or REDIM
}

// autoArray is an array without DIM: each dimension has the bounds 0 to 10.
type autoArray struct {
	name, elem string
	dims       int
}

// use declares the variable with the mangled name at the top of the current Go
// function, unless it is declared already.
func (g *CodeGenerator) use(name, goType string) {
	if !g.declared[name] {
		g.addHoistedVar(name, goType)
		g.declared[name] = true
	}
}

// useArray is use for an array that is accessed with dims subscripts (0 for
// A() without subscripts). It returns the Go name of the array.
func (g *CodeGenerator) useArray(name string, dims int) string {
	goName := g.arrayName(name)
	if g.declared[goName] {
		return goName
	}
	if dims == 0 {
		dims = 1
		if u := g.arrays[mangleName(name)]; u != nil && u.dims > 0 {
			dims = u.dims
		}
	}
	elem, known := g.goTypeForIdent(name), len(g.hoistedVars)
	g.use(goName, strings.Repeat("[]", dims)+elem)
	if len(g.hoistedVars) > known { // not a package-level variable
		g.autoArrays = append(g.autoArrays, autoArray{goName, elem, dims})
	}
	return goName
}

// arrayRef returns the Go code for the array with the Go name: a parameter can be
// a pointer to it, see arrayref.go.
func (g *CodeGenerator) arrayRef(goName string) string {
	if g.arrayPtrs[goName] {
		return "(*" + goName + "_ref)"
	}
	return goName
}

// arrayName returns the Go name of the array with the BASIC name.
func (g *CodeGenerator) arrayName(name string) string {
	mangled := mangleName(name)
	if g.arrays[mangled] != nil && g.scalars[mangled] {
		return mangled + "_arr"
	}
	return mangled
}

// declName returns the Go name of a variable in DIM or REDIM.
func (g *CodeGenerator) declName(d ast.DimDecl) string {
	if len(d.Dimensions) > 0 {
		return g.arrayName(d.Name + d.TypeSuffix)
	}
	return mangleName(d.Name + d.TypeSuffix)
}

// varType returns the declared Go type of the variable with the mangled name,
// or "" if it is not known yet.
func (g *CodeGenerator) varType(name string) string {
	if t, ok := g.hoistedTypes[name]; ok {
		return t
	}
	if g.sharedVars[name] && !g.hidden(name) {
		for _, pv := range g.packageVars {
			if pv.name == name {
				return pv.typ
			}
		}
	}
	return ""
}

// scalarType returns the Go type of the scalar with the BASIC name.
func (g *CodeGenerator) scalarType(name string) string {
	if t := g.varType(mangleName(name)); t != "" && !strings.HasPrefix(t, "[]") {
		return t
	}
	return g.goTypeForIdent(name)
}

// arrayElemType returns the Go type of the elements of the array with the
// BASIC name.
func (g *CodeGenerator) arrayElemType(name string) string {
	if t := g.varType(g.arrayName(name)); strings.HasPrefix(t, "[]") {
		return strings.TrimLeft(t, "[]")
	}
	return g.goTypeForIdent(name)
}

// declElemType returns the element type of an array in DIM or REDIM. A REDIM
// without AS keeps the type of the array.
func (g *CodeGenerator) declElemType(d ast.DimDecl) string {
	if d.ElementType == "" {
		return g.arrayElemType(d.Name + d.TypeSuffix)
	}
	if numericWidth(d.ElementType) >= 0 {
		return d.ElementType // a Go type, from autoArrayCode
	}
	return g.goTypeForDecl(d)
}

// goTypeForDim returns the full Go type of a variable in DIM or REDIM.
func (g *CodeGenerator) goTypeForDim(d ast.DimDecl) string {
	return strings.Repeat("[]", len(d.Dimensions)) + g.goTypeForDecl(d)
}

// constType returns the Go type of a constant: that of its suffix, or else of
// its value.
func (g *CodeGenerator) constType(s *ast.ConstStatement) string {
	if s.Name != "" && strings.ContainsAny(s.Name[len(s.Name)-1:], "%&!#$") {
		return g.goTypeForIdent(s.Name)
	}
	switch t := g.goTypeForExpr(s.Value); {
	case t == "float64" && !g.isDouble(s.Value): // 1 / 3
		return "float32"
	case t != "int":
		return t
	case g.intBits(s.Value) <= 15 && !g.hasLong(s.Value):
		return "int16"
	}
	return "int32"
}

// isBuiltinIdent reports whether the upper-cased name is a built-in function
// that emitIdentifier handles without parentheses.
func isBuiltinIdent(name string) bool {
	switch name {
	case "RND", "TIMER", "INKEY$", "DATE$", "TIME$", "ERR", "ERL", "ERADR",
		"COMMAND$", "FREEFILE", "CSRLIN":
		return true
	}
	return false
}

// isFuncName reports whether the BASIC name is a SUB, FUNCTION or DEF FN. S$ is
// not the name of SUB S or of a numeric FUNCTION S.
func (g *CodeGenerator) isFuncName(name string) bool {
	upper := strings.ToUpper(name)
	base := strings.TrimRight(upper, "%&!#$")
	if g.subFuncNames[upper] || base == upper || !g.subFuncNames[base] || g.program == nil {
		return g.subFuncNames[upper] || g.subFuncNames[base]
	}
	for _, stmt := range g.procedures() {
		declared, goT := "", ""
		switch s := stmt.(type) {
		case *ast.FunctionDeclaration:
			declared, goT = s.Name, g.goTypeForReturnType(s.ReturnType, s.Name)
		case *ast.DefFnDeclaration:
			declared, goT = s.Name, g.goTypeForIdent(s.Name)
		}
		if strings.EqualFold(strings.TrimRight(declared, "%&!#$"), base) && isStringType(name) == (goT == "string") {
			return true
		}
	}
	return false
}

// function returns the name, as it is declared, and the Go type of the FUNCTION
// or DEF FN that a call with the BASIC name means, or "". The call may lack the
// suffix of the declaration, or have one where the declaration has AS.
func (g *CodeGenerator) function(name string) (declared, goT string) {
	if g.program == nil || !g.isFuncName(name) {
		return "", ""
	}
	base := strings.TrimRight(name, "%&!#$")
	for _, stmt := range g.procedures() {
		var d, t string
		switch s := stmt.(type) {
		case *ast.FunctionDeclaration:
			d, t = s.Name, g.goTypeForReturnType(s.ReturnType, s.Name)
		case *ast.DefFnDeclaration:
			d, t = s.Name, g.goTypeForIdent(s.Name)
		default:
			continue
		}
		if strings.EqualFold(d, name) {
			return d, t
		}
		if declared == "" && strings.EqualFold(strings.TrimRight(d, "%&!#$"), base) &&
			(name == base || d == strings.TrimRight(d, "%&!#$") && t == g.goTypeForIdent(name)) {
			declared, goT = d, t
		}
	}
	return declared, goT
}

// procedures returns the SUBs, FUNCTIONs and DEF FNs of the program. It looks for
// them only once, because every call needs them.
func (g *CodeGenerator) procedures() []ast.Statement {
	if g.procStmts == nil {
		g.procStmts = []ast.Statement{}
		for _, stmt := range g.program.Statements {
			if isProcedure(stmt) {
				g.procStmts = append(g.procStmts, stmt)
			}
		}
	}
	return g.procStmts
}

// callType returns the Go type of a call of the FUNCTION or DEF FN, or "" if
// the BASIC name is no function.
func (g *CodeGenerator) callType(name string) string {
	_, goT := g.function(name)
	return goT
}

// ---------------------------------------------------------------------------
// Scopes
// ---------------------------------------------------------------------------

// hidden reports whether the current procedure does not see the package-level
// variable with the mangled name: it has a variable of its own instead.
func (g *CodeGenerator) hidden(name string) bool {
	name = strings.TrimSuffix(name, "_lower") // the lower bounds belong to the array
	return g.procLocal[name] || g.inSubOrFunc && g.mainOnly[name] && !g.procShared[name]
}

type varScope struct {
	autoArrays            []autoArray
	procShared, procLocal map[string]bool
	procStatic            map[string]bool
	localBounds           map[string]*arrayBounds
	arrayPtrs             map[string]bool
}

func (g *CodeGenerator) saveScope() varScope {
	return varScope{g.autoArrays, g.procShared, g.procLocal, g.procStatic, g.localBounds, g.arrayPtrs}
}

func (g *CodeGenerator) restoreScope(s varScope) {
	g.autoArrays, g.procShared, g.procLocal = s.autoArrays, s.procShared, s.procLocal
	g.procStatic = s.procStatic
	g.localBounds = s.localBounds
	g.arrayPtrs = s.arrayPtrs
}

// enterScope marks what is declared at the start of a procedure: the
// package-level variables that it sees, and its parameters.
func (g *CodeGenerator) enterScope(params []ast.Parameter, body []ast.Statement) {
	g.autoArrays = nil
	g.procShared, g.procLocal = make(map[string]bool), make(map[string]bool)
	g.procStatic = make(map[string]bool)
	g.arrayPtrs = make(map[string]bool)
	for _, stmt := range body {
		if s, ok := stmt.(*ast.ScopeStatement); ok {
			for i := range s.Variables {
				if s.Variables[i] == "" { // SUB name STATIC
					g.procStatic[""] = true
					continue
				}
				switch s.Modifier {
				case "SHARED":
					g.procShared[g.scopeName(s, i)] = true
				case "LOCAL", "STATIC":
					g.procLocal[g.scopeName(s, i)] = true
					g.procStatic[g.scopeName(s, i)] = s.Modifier == "STATIC"
				}
			}
		}
	}
	dimmed := make(map[string]bool)
	g.addDimNames(body, dimmed)
	for name := range dimmed {
		if !g.inSubOrFunc || g.constNames[name] { // a DIM hides a constant
			g.procLocal[name] = true
		}
	}
	for name := range g.packageVarSet {
		if !g.hidden(name) {
			g.declared[name] = true
			g.hoistedSet[name] = true
		}
	}
	for i, p := range params {
		name, goT := mangleName(p.Name), g.goTypeForParamType(p.Type, p.Name)
		if p.IsArray {
			name = g.arrayName(p.Name)
			g.arrayPtrs[name] = g.isArrayRef(&params[i])
			goT = strings.Repeat("[]", g.paramDims(&params[i])) + goT
		}
		g.declared[name] = true
		g.hoistedSet[name] = true
		g.hoistedTypes[name] = goT
	}
	g.collectLocalBounds(params, body)
}

// addDimNames adds the names in the DIM statements of body to names.
func (g *CodeGenerator) addDimNames(body []ast.Statement, names map[string]bool) {
	walkNodes(body, func(n any) bool {
		if s, ok := n.(*ast.DimStatement); ok {
			for _, d := range s.Declarations {
				names[g.declName(d)] = true
			}
		}
		return !isProcedure(n)
	})
}

// paramDims returns the number of dimensions of an array parameter.
func (g *CodeGenerator) paramDims(p *ast.Parameter) int {
	if a := g.arrayParams[p]; a != nil {
		return max(a.dims, 1)
	}
	return 1
}

// bodyDims returns the number of dimensions of an array parameter that its use
// in the body shows, or 0.
func bodyDims(p ast.Parameter, body []ast.Statement) int {
	dims := 0
	walkNodes(body, func(n any) bool {
		if a, ok := n.(*ast.ArrayAccess); ok && dims == 0 && mangleName(a.Name+a.TypeSuffix) == mangleName(p.Name) {
			dims = len(a.Indices)
		}
		return true
	})
	return dims
}

// boundsDims returns the highest dimension in the calls of UBOUND and LBOUND for an
// array parameter in body, or 0. The array can have more dimensions.
func boundsDims(p ast.Parameter, body []ast.Statement) (dims int) {
	walkNodes(body, func(n any) bool {
		if fc, ok := n.(*ast.FunctionCall); ok && isBoundsFunc(fc.Name) && len(fc.Args) == 2 && mangleName(wholeArray(fc.Args[0])) == mangleName(p.Name) {
			d, _ := intLiteral(fc.Args[1])
			dims = max(dims, int(d))
		}
		return true
	})
	return dims
}

// isStatic reports whether the variable with the mangled name keeps its value
// between the calls of the current procedure.
func (g *CodeGenerator) isStatic(name string) bool {
	if array := strings.TrimSuffix(name, "_lower"); g.localBounds[array] != nil && g.localBounds[array].lowerVar == name {
		name = array // the lower bounds live as long as the array
	}
	if static, ok := g.procStatic[name]; ok {
		return static
	}
	return g.procStatic[""]
}

// localDecls returns the declarations at the top of a procedure.
func (g *CodeGenerator) localDecls() string { return g.varDecls(false) }

// varDecls returns the declarations of the static or of the other variables of
// a procedure.
func (g *CodeGenerator) varDecls(static bool) string {
	var decls, uses strings.Builder
	for _, hv := range g.hoistedVars {
		if g.isStatic(hv.name) == static {
			decls.WriteString("\tvar " + hv.name + " " + hv.typ + "\n")
			// Suppress unused variable errors for hoisted variables.
			uses.WriteString("\t_ = " + hv.name + "\n")
		}
	}
	return decls.String() + uses.String() + g.autoArrayCode(static)
}

// wrapStatics gives a procedure its static variables. The procedure is the
// text of funcBuf from start, a Go function with the given name and signature.
// It becomes a closure, created once, that shares the variables in decls:
//
//	var S func()
//
//	func init() {
//		var N float32
//		S = func() { ... }
//	}
//
// So every variable keeps its name, also if it hides a variable of the main
// program. The assignment in init lets the procedure call itself.
func (g *CodeGenerator) wrapStatics(start int, name, signature, decls string) {
	if decls == "" {
		return
	}
	header := "func " + name
	fn := strings.TrimPrefix(strings.TrimSpace(g.funcBuf.String()[start:]), header)
	g.funcBuf.Truncate(start)
	g.funcWriteLinef(0, "var %s func%s\n\nfunc init() {", name, signature)
	g.funcBuf.WriteString(decls)
	g.funcWriteLinef(1, "%s = func%s", name, strings.ReplaceAll(fn, "\n", "\n\t"))
	g.funcWriteLine(0, "}\n")
}

// autoArrayCode returns the code that creates the static or the other arrays
// without DIM.
func (g *CodeGenerator) autoArrayCode(static bool) string {
	saved, savedIndent := g.buf, g.indent
	defer func() { g.buf, g.indent = saved, savedIndent }()
	g.buf, g.indent = bytes.Buffer{}, 1
	for _, a := range g.autoArrays {
		if g.isStatic(a.name) != static {
			continue
		}
		if a.dims == 1 && (g.optionBase() == 0 || g.boundsOf(a.name).lowerVar == "") {
			g.writeLinef("%s = make([]%s, %d)", a.name, a.elem, 11-g.optionBase())
			continue
		}
		d := ast.DimDecl{ElementType: a.elem}
		for range a.dims {
			d.Dimensions = append(d.Dimensions, ast.DimRange{Upper: &ast.NumberLiteral{Value: 10}})
		}
		g.emitMultiDimArray(a.name, d)
	}
	return g.buf.String()
}

// ---------------------------------------------------------------------------
// Pre-passes
// ---------------------------------------------------------------------------

// walkNodes calls visit for every AST node (a pointer) in root, which is a node
// or a slice of nodes. If visit returns false, the node is not entered.
// Reflection keeps the walk complete when node types are added.
func walkNodes(root any, visit func(node any) bool) {
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			walk(v.Elem())
		case reflect.Pointer:
			if !v.IsNil() && visit(v.Interface()) {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := range v.Len() {
				walk(v.Index(i))
			}
		case reflect.Struct:
			for i := range v.NumField() {
				walk(v.Field(i))
			}
		}
	}
	walk(reflect.ValueOf(root))
}

// isProcedure reports whether node is a declaration with its own scope.
func isProcedure(node any) bool {
	switch node.(type) {
	case *ast.SubDeclaration, *ast.FunctionDeclaration, *ast.DefFnDeclaration:
		return true
	}
	return false
}

// collectUsage fills g.arrays and g.scalars for the whole program.
func (g *CodeGenerator) collectUsage(program *ast.Program) {
	arrayParams := make(map[string][]ast.Parameter) // by upper-cased procedure name
	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			arrayParams[strings.ToUpper(s.Name)] = s.Params
		case *ast.FunctionDeclaration:
			arrayParams[strings.ToUpper(s.Name)] = s.Params
		}
	}

	array := func(name string, dims int) *arrayUse {
		u := g.arrays[mangleName(name)]
		if u == nil {
			u = &arrayUse{elem: g.goTypeForIdent(name)}
			g.arrays[mangleName(name)] = u
		}
		if u.dims == 0 {
			u.dims = dims
		}
		return u
	}
	scalar := func(name string) { g.scalars[mangleName(name)] = true }

	// An array may be named without parentheses in GET, PUT and as an argument.
	bare := make(map[*ast.Identifier]bool)
	markBare := func(e ast.Expression) {
		if id, ok := e.(*ast.Identifier); ok {
			bare[id] = true
			array(id.Name+id.TypeSuffix, 0)
		}
	}
	call := func(name string, args []ast.Expression) {
		for i, p := range arrayParams[strings.ToUpper(name)] {
			if p.IsArray && i < len(args) {
				markBare(args[i])
			}
		}
	}
	params := func(list []ast.Parameter) {
		for _, p := range list {
			if p.IsArray {
				array(p.Name, 0)
			} else {
				scalar(p.Name)
			}
		}
	}
	decls := func(list []ast.DimDecl) {
		for _, d := range list {
			name := d.Name + d.TypeSuffix
			if len(d.Dimensions) == 0 {
				scalar(name)
			} else if u := array(name, 0); !u.declared {
				*u = arrayUse{len(d.Dimensions), g.goTypeForDecl(d), true}
			}
		}
	}

	walkNodes(program.Statements, func(node any) bool {
		switch n := node.(type) {
		case *ast.Identifier:
			if !bare[n] {
				scalar(n.Name + n.TypeSuffix)
			}
		case *ast.ArrayAccess:
			if name := n.Name + n.TypeSuffix; g.isFuncName(name) {
				call(name, n.Indices)
			} else {
				array(name, len(n.Indices))
			}
		case *ast.FunctionCall:
			call(n.Name, n.Args)
			if isBoundsFunc(n.Name) && len(n.Args) > 0 {
				markBare(n.Args[0])
			}
		case *ast.DimStatement:
			decls(n.Declarations)
		case *ast.RedimStatement:
			decls(n.Declarations)
		case *ast.EraseStatement:
			for _, name := range n.Names {
				array(name, 0)
			}
		case *ast.ScopeStatement:
			for i, name := range n.Variables {
				if i < len(n.IsArray) && n.IsArray[i] {
					u := array(name, 0)
					if i < len(n.Decls) && n.Decls[i].ElementType != "" && !u.declared {
						u.elem = g.goTypeForDecl(n.Decls[i])
					}
				} else if n.Modifier == "STATIC" || n.Modifier == "LOCAL" {
					scalar(name)
				}
			}
			decls(arrayDecls(n))
		case *ast.ConstStatement:
			scalar(n.Name)
		case *ast.LsetStatement:
			if n.Target == nil || isScalar(n.Target) {
				scalar(n.Variable)
			}
		case *ast.RsetStatement:
			if n.Target == nil || isScalar(n.Target) {
				scalar(n.Variable)
			}
		case *ast.FieldStatement:
			for _, f := range n.Fields {
				scalar(f.VarName)
			}
		case *ast.GraphicsGetStatement:
			markBare(n.ArrayVar)
		case *ast.GraphicsPutStatement:
			markBare(n.ArrayVar)
		case *ast.PaletteStatement:
			markBare(n.Array)
		case *ast.SubDeclaration:
			params(n.Params)
		case *ast.FunctionDeclaration:
			params(n.Params)
		case *ast.DefFnDeclaration:
			params(n.Params)
		}
		return true
	})
}

// scopeIsArray reports whether variable i of a scope statement is an
// array. In SHARED and COMMON without parentheses it is an array only if the program
// has no scalar of that name.
func (g *CodeGenerator) scopeIsArray(s *ast.ScopeStatement, i int) bool {
	name := mangleName(s.Variables[i])
	if s.Modifier == "STATIC" || s.Modifier == "LOCAL" {
		return i < len(s.IsArray) && s.IsArray[i]
	}
	return i < len(s.IsArray) && s.IsArray[i] || g.arrays[name] != nil && !g.scalars[name]
}

// scopeName returns the Go name of variable i of a scope statement.
func (g *CodeGenerator) scopeName(s *ast.ScopeStatement, i int) string {
	if g.scopeIsArray(s, i) {
		return g.arrayName(s.Variables[i])
	}
	return mangleName(s.Variables[i])
}

// addSharedVar makes variable i of SHARED or COMMON SHARED a package-level
// variable.
func (g *CodeGenerator) addSharedVar(s *ast.ScopeStatement, i int) {
	g.addMainVar(s.Variables[i], g.scopeIsArray(s, i))
}

// addMainVar makes a variable of the main program a package-level variable.
func (g *CodeGenerator) addMainVar(name string, isArray bool) {
	goName, goT := mangleName(name), g.goTypeForIdent(name)
	if isArray {
		goName = g.arrayName(name)
	}
	if g.packageVarSet[goName] {
		g.addPackageVar(goName, "") // only makes it visible
		return
	}
	// The type is known from the DIM in the main program.
	found := false
	walkNodes(g.program.Statements, func(n any) bool {
		var decls []ast.DimDecl
		switch s := n.(type) {
		case *ast.DimStatement:
			decls = s.Declarations
		case *ast.RedimStatement:
			decls = s.Declarations
		case *ast.ScopeStatement: // STATIC A(5), COMMON P AS PT
			decls = typedDecls(s)
		}
		for _, d := range decls {
			if !found && len(d.Dimensions) > 0 == isArray && strings.EqualFold(d.Name+d.TypeSuffix, name) {
				goT, found = g.goTypeForDim(d), true
			}
		}
		return !isProcedure(n)
	})
	if !isArray && !found {
		goT = g.sharedType(name, goT)
	}
	if isArray && !found {
		// Another procedure may have the DIM. Until then the array has the
		// implicit bounds.
		dims, elem := 1, goT
		if u := g.arrays[mangleName(name)]; u != nil {
			dims, elem = max(u.dims, 1), u.elem
		}
		goT = strings.Repeat("[]", dims) + elem
		g.autoArrays = append(g.autoArrays, autoArray{goName, elem, dims})
	}
	g.addPackageVar(goName, goT)
}

// collectDefFnGlobals makes the main program variables that a DEF FN uses
// package-level variables, because a DEF FN becomes a Go function of its own.
// SUBs and FUNCTIONs do not see them.
func (g *CodeGenerator) collectDefFnGlobals(stmts []ast.Statement) {
	for _, stmt := range stmts {
		fn, ok := stmt.(*ast.DefFnDeclaration)
		if !ok {
			continue
		}
		local := make(map[string]bool)
		for _, p := range fn.Params {
			if p.IsArray {
				local[g.arrayName(p.Name)] = true
			} else {
				local[mangleName(p.Name)] = true
			}
		}
		g.addDimNames(fn.Body, local)
		walkNodes(fn.Body, func(n any) bool {
			switch s := n.(type) {
			case *ast.ScopeStatement:
				if s.Modifier == "SHARED" {
					break // variables of the main program
				}
				for i := range s.Variables {
					local[g.scopeName(s, i)] = true
				}
			case *ast.ConstStatement:
				local[mangleName(s.Name)] = true
			}
			return true
		})

		add := func(name string, isArray bool) {
			goName := mangleName(name)
			if isArray {
				goName = g.arrayName(name)
			}
			isFunc := g.subFuncNames[strings.ToUpper(name)] || isArray && g.isFuncName(name)
			if local[goName] || g.packageVarSet[goName] || isFunc {
				return
			}
			g.addMainVar(name, isArray)
			g.mainOnly[goName] = true
		}
		var bare *ast.Identifier // the array in LBOUND(A)
		visit := func(n any) bool {
			switch n := n.(type) {
			case *ast.Identifier:
				if name := n.Name + n.TypeSuffix; n == bare {
					add(name, true)
				} else if !isBuiltinIdent(strings.ToUpper(name)) {
					add(name, false)
				}
			case *ast.RedimStatement:
				for _, d := range n.Declarations {
					add(d.Name+d.TypeSuffix, true)
				}
			case *ast.EraseStatement:
				for _, nm := range n.Names {
					add(nm, true)
				}
			case *ast.ArrayAccess:
				add(n.Name+n.TypeSuffix, true)
			case *ast.FunctionCall:
				if isBoundsFunc(n.Name) && len(n.Args) > 0 {
					bare, _ = n.Args[0].(*ast.Identifier)
				}
			}
			return true
		}
		walkNodes(fn.Body, visit)
		if fn.SingleLineExpr != nil {
			walkNodes(fn.SingleLineExpr, visit)
		}
	}
}
