package vm

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Procedures: SUB, FUNCTION and DEF FN
//
// All three are compiled once, as a body that is entered with OpCall and left
// with OpRet.  Every call gets its own CallFrame with its own variables, which
// is what makes recursion work.
//
// Calling convention:
//   caller: push scalar arguments L-to-R (OpPushArray for whole arrays), OpCall
//   callee: bind the parameters R-to-L, OpEnter, body, push the result, OpRet
//   caller: copy changed by-reference parameters back, use the result
//
// A by-reference argument with the type of the parameter needs no copy: OpRefArg
// makes the parameter another name of the variable, see references.go.
// ---------------------------------------------------------------------------

type procKind byte

const (
	procSub procKind = iota
	procFunction
	procDefFn
)

type varScope byte

const (
	scopeDefault varScope = iota
	scopeLocal
	scopeGlobal
	scopeStatic
)

// procInfo describes one SUB, FUNCTION or DEF FN.
type procInfo struct {
	name   string // upper case, with type suffix
	kind   procKind
	params []ast.Parameter
	addr   int // instruction index of the body, -1 until it is compiled

	returnType string // AS type of a FUNCTION, or ""

	locals    map[string]int32    // local variable name -> constant pool index
	scope     map[string]varScope // names with an explicit scope, and the parameters
	allStatic bool                // SUB name (...) STATIC
}

func newProc(name string, kind procKind, params []ast.Parameter) *procInfo {
	return &procInfo{
		name:   strings.ToUpper(name),
		kind:   kind,
		params: params,
		addr:   -1,
		locals: make(map[string]int32),
		scope:  make(map[string]varScope),
	}
}

const typeSuffixes = "%&!#$"

func stripSuffix(name string) string {
	if name != "" && strings.ContainsRune(typeSuffixes, rune(name[len(name)-1])) {
		return name[:len(name)-1]
	}
	return name
}

// sameProcName reports whether a and b (upper case) name the same function: they
// are equal, or they differ only because one of them has no type suffix.
func sameProcName(a, b string) bool {
	return a == b || stripSuffix(a) == b || stripSuffix(b) == a
}

// isResult reports whether the variable key is the result variable of p. In a
// numeric FUNCTION F, F% and F! are the result but F$ is another variable.
func (c *Compiler) isResult(p *procInfo, key string) bool {
	if p.kind == procSub || p.scope[key] != scopeDefault || !sameProcName(key, p.name) {
		return false
	}
	if key == p.name || stripSuffix(p.name) == key {
		return true
	}
	return strings.HasSuffix(key, "$") == (c.typeOf(c.localIndexIn(p, p.name)) == '$')
}

// lookupProc finds a procedure by its full name, then without the type suffix,
// then (for a name without a suffix) with any suffix.
func lookupProc(m map[string]*procInfo, name string) *procInfo {
	key := strings.ToUpper(name)
	if p := m[key]; p != nil {
		return p
	}
	base := stripSuffix(key)
	if base != key {
		return m[base]
	}
	for _, s := range typeSuffixes {
		if p := m[base+string(s)]; p != nil {
			return p
		}
	}
	return nil
}

// collectDecls registers all procedures, shared variables and arrays before any
// code is emitted, so that a call can be compiled before the definition is seen.
func (c *Compiler) collectDecls(stmts []ast.Statement) {
	// The constants of the main program have their value before the first statement.
	for _, stmt := range stmts {
		if s, ok := stmt.(*ast.ConstStatement); ok {
			if v, err := c.evalConstExpr(s.Name, s.Value); err == nil { // else reported later
				c.constMap[strings.ToUpper(s.Name)] = v
			}
		}
	}
	for _, stmt := range stmts {
		if s, ok := stmt.(*ast.TypeBlockStatement); ok {
			c.collectType(s)
		}
	}
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			c.registerProc(c.procs, newProc(s.Name, procSub, s.Params), s.IsForward)
			c.collectShared(s.Body)
			c.collectArrays(s.Body)
		case *ast.FunctionDeclaration:
			p := newProc(s.Name, procFunction, s.Params)
			p.returnType = strings.ToUpper(s.ReturnType)
			c.registerProc(c.procs, p, s.IsForward)
			c.collectShared(s.Body)
			c.collectArrays(s.Body)
		case *ast.DefFnDeclaration:
			c.registerProc(c.defFns, newProc(s.Name, procDefFn, s.Params), false)
			c.collectArrays(s.Body)
		case *ast.DimStatement:
			for _, d := range s.Declarations {
				key := strings.ToUpper(d.Name + d.TypeSuffix)
				if s.IsShared {
					c.shared[key] = true
				}
				c.declareGlobal(d, len(d.Dimensions) > 0)
			}
		case *ast.RedimStatement:
			for _, d := range s.Declarations {
				if key := strings.ToUpper(d.Name + d.TypeSuffix); s.IsShared {
					c.shared[key] = true
					c.declareGlobal(d, true)
				}
			}
		case *ast.ScopeStatement:
			if s.Modifier == "SHARED" || s.IsShared {
				for _, v := range s.Variables {
					c.shared[strings.ToUpper(v)] = true
				}
			}
			c.declareShared(s)
		}
	}
	c.collectArrays(stmts)
}

// collectType registers a TYPE. The lengths of its STRING * n fields become
// literals: a procedure can have another constant with the same name.
func (c *Compiler) collectType(s *ast.TypeBlockStatement) {
	fields := slices.Clone(s.Fields)
	for i, f := range fields {
		if f.Length != nil {
			n, _ := c.constLength(f.Length, s.BasePos.Line)
			fields[i].Length = &ast.NumberLiteral{BasePos: s.BasePos, Value: float64(n), NumType: ast.NumInt}
		}
	}
	c.typeDefMap[strings.ToUpper(s.Name)] = fields
}

// declareGlobal records the type of a variable or array of the main program.
func (c *Compiler) declareGlobal(d ast.DimDecl, isArray bool) {
	key := strings.ToUpper(d.Name + d.TypeSuffix)
	if isArray {
		key += arrayMark
	}
	c.declareType(c.globalIndex(key), d.ElementType)
	c.declareFixed(c.globalIndex(key), d)
}

func (c *Compiler) registerProc(m map[string]*procInfo, p *procInfo, forward bool) {
	if forward && m[p.name] != nil {
		return
	}
	m[p.name] = p
	for _, param := range p.params {
		if param.IsArray {
			c.arrayNames[strings.ToUpper(param.Name)] = true
		}
	}
}

func (c *Compiler) collectArrays(stmts []ast.Statement) {
	for _, stmt := range stmts {
		var decls []ast.DimDecl
		switch s := stmt.(type) {
		case *ast.DimStatement:
			decls = s.Declarations
		case *ast.RedimStatement:
			decls = s.Declarations
		case *ast.ScopeStatement:
			decls = s.Decls
		}
		for _, d := range decls {
			if len(d.Dimensions) > 0 {
				c.arrayNames[strings.ToUpper(d.Name+d.TypeSuffix)] = true
			}
		}
	}
}

// findArrayProc returns the procedure that name(...) calls, or nil when it is an
// array element.  The parser cannot tell the two apart.
func (c *Compiler) findArrayProc(name string) *procInfo {
	key := strings.ToUpper(name)
	if p := c.procs[key]; p != nil {
		return p
	}
	if c.arrayNames[key] {
		return nil
	}
	p := lookupProc(c.procs, key)
	if p != nil && p.name != key && stripSuffix(key) != key {
		// S$(1) is an array beside SUB S and beside a numeric FUNCTION S.
		isStr := p.returnType == "STRING" || p.returnType == "" && c.typeOf(c.localIndexIn(p, p.name)) == '$'
		if p.kind == procSub || isStr != strings.HasSuffix(key, "$") {
			return nil
		}
	}
	return p
}

// findBareProc returns the function without parameters that a plain identifier
// calls, or nil when the identifier is a variable.
func (c *Compiler) findBareProc(name string) *procInfo {
	key := strings.ToUpper(name)
	if p := c.proc; p != nil && p.kind == procFunction && len(p.params) == 0 && c.isResult(p, key) {
		if c.storing {
			return nil
		}
		return p // a FUNCTION without parameters calls itself
	}
	if c.proc != nil && (c.proc.scope[key] != scopeDefault || c.isResult(c.proc, key)) {
		return nil
	}
	p := c.procs[key]
	if p == nil {
		p = c.defFns[key]
	}
	if p == nil && stripSuffix(key) == key { // F for FUNCTION F%
		if p = lookupProc(c.procs, key); p == nil {
			p = lookupProc(c.defFns, key)
		}
	}
	if p == nil || p.kind == procSub || len(p.params) > 0 {
		return nil
	}
	return p
}

// asTarget runs compile, which reads the old value of target for a statement that
// stores into it: there the name of a FUNCTION is its result and not a call.
func (c *Compiler) asTarget(target ast.Expression, compile func()) {
	_, c.storing = target.(*ast.Identifier)
	compile()
	c.storing = false
}

// compileTargetRef is compileRefArg for a variable that the statement changes.
func (c *Compiler) compileTargetRef(target ast.Expression, line int) (ref copyBack, ok bool) {
	c.asTarget(target, func() { ref, ok = c.compileRefArg(target, line) })
	return ref, ok
}

// ---------------------------------------------------------------------------
// Variable scope
// ---------------------------------------------------------------------------

// scopedIndex returns the constant pool index of variable key as seen by the
// procedure being compiled.  owner is the name whose scope decides: the record
// variable for a TYPE field, else key itself.
func (c *Compiler) scopedIndex(key, owner string) int32 {
	p := c.proc
	if p == nil {
		return c.globalIndex(key)
	}
	if strings.HasPrefix(key, "__") { // hidden temporary of the compiler
		return c.localIndex(key)
	}
	if c.isResult(p, key) {
		return c.localIndex(p.name)
	}
	scope := p.scope[owner]
	if scope == scopeDefault {
		switch {
		case p.kind == procDefFn || c.shared[owner]:
			scope = scopeGlobal
		case p.allStatic:
			scope = scopeStatic
		default:
			scope = scopeLocal
		}
	}
	switch scope {
	case scopeGlobal:
		return c.globalIndex(key)
	case scopeStatic:
		return c.globalIndex(p.name + ":" + key)
	default:
		return c.localIndex(key)
	}
}

func (c *Compiler) globalIndex(key string) int32 {
	if idx, ok := c.varIndex[key]; ok {
		return idx
	}
	idx := c.addConstant(StringVal(strings.TrimSuffix(key, arrayMark)))
	c.varIndex[key] = idx
	return idx
}

// localIndex interns a local name of the procedure being compiled.
func (c *Compiler) localIndex(key string) int32 {
	return c.localIndexIn(c.proc, key)
}

// localIndexIn interns a local name of p.  Each procedure has its own constants for
// its names, so that emit can see from the operand that the local form of an
// opcode is needed, and typeOf which type the variable has in p.
func (c *Compiler) localIndexIn(p *procInfo, key string) int32 {
	if idx, ok := p.locals[key]; ok {
		return idx
	}
	idx := c.addConstant(StringVal(strings.TrimSuffix(key, arrayMark)))
	p.locals[key] = idx
	c.isLocal[idx] = true
	return idx
}

// localOps maps the variable opcodes to the form that uses the call frame.
var localOps = map[Opcode]Opcode{
	OpLoad:       OpLoadLocal,
	OpStore:      OpStoreLocal,
	OpLoadArray:  OpLoadArrayLocal,
	OpStoreArray: OpStoreArrayLocal,
	OpPushArray:  OpPushArrayLocal,
}

// compileScope handles SHARED, STATIC, LOCAL and COMMON.  At module level the
// names were already collected by collectDecls.
func (c *Compiler) compileScope(s *ast.ScopeStatement) {
	if c.proc == nil {
		c.declareScopeTypes(s)
		return
	}
	scope := scopeGlobal
	switch s.Modifier {
	case "LOCAL":
		scope = scopeLocal
	case "STATIC":
		scope = scopeStatic
	}
	for _, v := range s.Variables {
		key := strings.ToUpper(strings.TrimSpace(v))
		if key == "" {
			// "SUB name (...) STATIC": no names, all variables are static.
			c.proc.allStatic = scope == scopeStatic
			continue
		}
		c.proc.scope[key] = scope
		if scope != scopeGlobal {
			delete(c.constMap, key)
		}
	}
	c.declareScopeTypes(s)
}

// declareScopeTypes handles the AS types and the bounds in a scope statement.
func (c *Compiler) declareScopeTypes(s *ast.ScopeStatement) {
	for i, d := range s.Decls {
		if len(d.Dimensions) > 0 {
			c.compileDimDecl(d, true, s.Pos().Line)
		} else if d.ElementType != "" {
			idx := c.getVarIndex(d.Name + d.TypeSuffix)
			if s.IsArray[i] {
				idx = c.getArrayIndex(d.Name + d.TypeSuffix)
			}
			c.declareType(idx, d.ElementType)
			c.declareFixed(idx, d)
		}
	}
}

// collectShared notes the types in the SHARED statements of a procedure: the
// main program uses the same variables.
func (c *Compiler) collectShared(body []ast.Statement) {
	for _, stmt := range body {
		if s, ok := stmt.(*ast.ScopeStatement); ok && s.Modifier == "SHARED" {
			c.declareShared(s)
		}
	}
}

func (c *Compiler) declareShared(s *ast.ScopeStatement) {
	for i, d := range s.Decls {
		if d.ElementType != "" {
			c.declareGlobal(d, len(d.Dimensions) > 0 || s.IsArray[i])
		}
	}
}

// ---------------------------------------------------------------------------
// Bodies
// ---------------------------------------------------------------------------

// compileProc emits the body of a procedure.  For a single-line DEF FN, expr is
// the result and body is nil.
func (c *Compiler) compileProc(m map[string]*procInfo, decl *procInfo, body []ast.Statement, expr ast.Expression, line int) {
	p := m[decl.name]
	if p == nil { // nested in a block, not seen by collectDecls
		c.registerProc(m, decl, false)
		p = decl
	} else {
		p.params = decl.params
		p.returnType = decl.returnType
	}

	skipJump := c.emitJump(OpJmp, line)
	p.addr = c.currentAddr()

	outer, outerLoops, outerConsts := c.proc, c.loopStack, c.constMap
	c.proc, c.loopStack, c.constMap = p, nil, maps.Clone(c.constMap)

	for _, param := range p.params {
		key := strings.ToUpper(param.Name)
		p.scope[key] = scopeLocal
		delete(c.constMap, key) // hidden by the parameter
		c.declareType(c.localIndexIn(p, paramKey(param)), param.Type)
	}
	if p.kind != procSub {
		c.declareType(c.localIndex(p.name), p.returnType)
	}
	// The last argument is on top of the stack, so bind R-to-L.
	for i := len(p.params) - 1; i >= 0; i-- {
		param := p.params[i]
		idx := c.localIndex(paramKey(param))
		if fields, ok := c.recordFields(param); ok {
			op := OpStore
			if p.byRef(param) {
				op = OpStoreParam
			}
			if param.IsArray {
				op = OpBindArray
			}
			for j := len(fields) - 1; j >= 0; j-- {
				c.emit(op, c.fieldIndex(paramKey(param), strings.ToUpper(fields[j].Name)), line)
			}
			continue
		}
		switch {
		case param.IsArray:
			c.emit(OpBindArray, idx, line)
		case p.byRef(param):
			c.emit(OpStoreParam, idx, line)
		default:
			c.emit(OpStore, idx, line)
		}
	}
	c.emit(OpEnter, 0, line)

	for _, stmt := range body {
		c.compileStatement(stmt)
	}
	if expr != nil {
		c.compileExpression(expr)
		c.emitConvert(c.localIndex(p.name), line)
		c.emit(OpRet, 0, line)
	} else {
		c.emitProcReturn(line)
	}

	c.proc, c.loopStack, c.constMap = outer, outerLoops, outerConsts
	c.patchJump(skipJump)
}

// paramKey returns the key of a parameter in procInfo.locals.
func paramKey(param ast.Parameter) string {
	if param.IsArray {
		return strings.ToUpper(param.Name) + arrayMark
	}
	return strings.ToUpper(param.Name)
}

// byRef reports whether changes of a scalar parameter are visible to the caller.
// DEF FN always gets its arguments by value.
func (p *procInfo) byRef(param ast.Parameter) bool {
	return p.kind != procDefFn && !param.IsByVal && !param.IsArray
}

// emitProcReturn leaves the current procedure.  A SUB returns a dummy 0, so that
// every call leaves exactly one value on the stack.
func (c *Compiler) emitProcReturn(line int) {
	if c.proc != nil {
		if c.proc.kind == procSub {
			c.emit(OpPush, c.addConstant(IntVal(0)), line)
		} else {
			c.emit(OpLoad, c.localIndex(c.proc.name), line)
		}
	}
	c.emit(OpRet, 0, line)
}

// ---------------------------------------------------------------------------
// Calls
// ---------------------------------------------------------------------------

// copyBack describes a by-reference argument that is written after the call.
type copyBack struct {
	param   int32   // local name of the parameter in the callee
	op      Opcode  // OpStore or OpStoreArray
	target  int32   // variable or array of the caller
	indices []int32 // temporaries that hold the array indexes
}

// compileCall emits a call that leaves one value on the stack.  p is nil when no
// procedure of that name exists.
func (c *Compiler) compileCall(p *procInfo, name string, args []ast.Expression, line int) {
	if p == nil {
		c.addError("undefined SUB/FUNCTION %q", name)
		return
	}
	if len(args) != len(p.params) {
		c.addError("%s expects %d argument(s), got %d at line %d", p.name, len(p.params), len(args), line)
		return
	}

	var backs []copyBack
	var fixed []int32 // arrays of STRING * n
	for i, arg := range args {
		param := p.params[i]
		fields, isRecord := c.recordFields(param)
		if param.IsArray {
			c.checkArrayArg(arg, p, param, isRecord, line)
			fixed = append(fixed, c.boundsArray(arg))
			c.compileArrayArg(arg, param, fields, p.name, line)
			continue
		}
		if isRecord {
			backs = append(backs, c.compileRecordArg(arg, p, param, fields, line)...)
			continue
		}
		if p.byRef(param) {
			if back, ok := c.compileRefArg(arg, line); ok {
				back.param = c.localIndexIn(p, strings.ToUpper(param.Name))
				c.declareType(back.param, param.Type)
				backs = append(backs, back)
				continue
			}
		}
		c.compileExpression(arg)
	}

	backs = c.emitRefArgs(backs, line)
	if p.addr >= 0 {
		c.emit(OpCall, int32(p.addr), line)
	} else {
		c.subPatches = append(c.subPatches, subPatch{instrIndex: c.emitJump(OpCall, line), proc: p})
	}

	for _, idx := range fixed {
		c.emitFixArray(idx, line) // the procedure has a normal string array
	}
	for _, b := range backs {
		// An unchanged parameter is not written back: the callee may have changed
		// the same variable by another way (SHARED, or passed twice).
		c.emit(OpParamChanged, b.param, line)
		skip := c.emitJump(OpJmpFalse, line)
		for _, idx := range b.indices {
			c.emit(OpLoad, idx, line)
		}
		c.emit(OpLoadParam, b.param, line)
		c.emit(b.op, b.target, line)
		c.patchJump(skip)
	}
}

// recordFields returns the fields of a parameter that is a TYPE record.
func (c *Compiler) recordFields(param ast.Parameter) ([]ast.TypeField, bool) {
	typeName := strings.ToUpper(param.Type)
	_, ok := c.typeDefMap[typeName]
	return c.flatFields(typeName), ok
}

// compileRecordArg passes a record: it pushes all fields, because each field is a
// variable of its own.
func (c *Compiler) compileRecordArg(arg ast.Expression, p *procInfo, param ast.Parameter, fields []ast.TypeField, line int) []copyBack {
	byRef := p.byRef(param)
	if g, ok := arg.(*ast.GroupExpr); ok {
		arg, byRef = g.Inner, false
	}
	typeName := strings.ToUpper(param.Type)
	if c.recordOf(arg) != typeName {
		c.addError("%s expects a %s record at line %d", p.name, typeName, line)
		return nil
	}
	arg = c.fixIndexes(arg)
	var backs []copyBack
	for _, f := range fields {
		back, _ := c.compileRefArg(&ast.FieldAccessExpression{BasePos: arg.Pos(), Object: arg, Field: f.Name}, line)
		if byRef {
			back.param = c.localIndexIn(p, strings.ToUpper(param.Name+"."+stripSuffix(f.Name)))
			backs = append(backs, back)
		}
	}
	return backs
}

// compileArrayArg passes an array. An array of records is one array for each of
// its fields.
func (c *Compiler) compileArrayArg(arg ast.Expression, param ast.Parameter, fields []ast.TypeField, proc string, line int) {
	name := ""
	switch a := arg.(type) {
	case *ast.Identifier:
		name = a.Name + a.TypeSuffix
	case *ast.ArrayAccess:
		if len(a.Indices) == 0 {
			name = a.Name + a.TypeSuffix
		}
	}
	if name == "" {
		c.addError("%s expects an array argument at line %d", proc, line)
		return
	}
	idx := c.getArrayIndex(name)
	if got := c.recVars[idx]; (got != "" || len(fields) > 0) && got != strings.ToUpper(param.Type) {
		c.addError("%s expects another type of array at line %d", proc, line)
		return
	}
	if len(fields) == 0 {
		c.emit(OpPushArray, idx, line)
	}
	for _, f := range fields {
		c.emit(OpPushArray, c.fieldIndex(strings.ToUpper(name)+arrayMark, strings.ToUpper(f.Name)), line)
	}
}

// compileRefArg pushes the value of a variable or array element and describes
// where the callee's value goes afterwards.  It returns false, with nothing
// emitted, for any other expression.
func (c *Compiler) compileRefArg(arg ast.Expression, line int) (copyBack, bool) {
	if c.recordOf(arg) != "" {
		return copyBack{}, false // see compileRecordArg
	}
	switch a := arg.(type) {
	case *ast.Identifier:
		name := a.Name + a.TypeSuffix
		if _, isConst := c.constMap[strings.ToUpper(name)]; isConst || c.findBareProc(name) != nil {
			return copyBack{}, false
		}
		if _, ok := bareBuiltin(name); ok {
			return copyBack{}, false
		}
		idx := c.getVarIndex(name)
		c.emit(OpLoad, idx, line)
		return copyBack{op: OpStore, target: idx}, true

	case *ast.FieldAccessExpression:
		ref, ok := c.fieldRef(a)
		if !ok {
			return copyBack{}, false
		}
		if len(ref.indices) > 0 {
			return c.compileRefElement(ref.idx, ref.indices, line), true
		}
		c.emit(OpLoad, ref.idx, line)
		return copyBack{op: OpStore, target: ref.idx}, true

	case *ast.ArrayAccess:
		name := a.Name + a.TypeSuffix
		if len(a.Indices) == 0 || c.findArrayProc(name) != nil {
			return copyBack{}, false
		}
		return c.compileRefElement(c.getArrayIndex(name), a.Indices, line), true
	}
	return copyBack{}, false
}

// compileRefElement is compileRefArg for an element of the array idx.
func (c *Compiler) compileRefElement(idx int32, indices []ast.Expression, line int) copyBack {
	// Evaluate the indexes once: the callee may change their variables.
	c.refTemps++
	back := copyBack{op: OpStoreArray, target: idx}
	site := c.refTemps // nested calls take their own number
	for i, e := range indices {
		tmp := c.getVarIndex(fmt.Sprintf("__ref%d_%d", site, i))
		back.indices = append(back.indices, tmp)
		c.compileExpression(e)
		c.emit(OpStore, tmp, line)
	}
	for _, tmp := range back.indices {
		c.emit(OpLoad, tmp, line)
	}
	c.markDims(back.target, len(indices))
	c.emit(OpLoadArray, back.target, line)
	return back
}

// fieldIndex returns the flat variable "var.field" of a TYPE record field.  It has
// the scope of the record variable owner, which has the arrayMark for an array.
func (c *Compiler) fieldIndex(owner, field string) int32 {
	field = stripSuffix(field)
	name, isArray := strings.CutSuffix(owner, arrayMark)
	key := name + "." + field
	if isArray {
		key += arrayMark
	}
	idx := c.scopedIndex(key, name)
	c.declareFieldType(idx, c.recVars[c.scopedIndex(owner, name)], field)
	return idx
}
