package codegen

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// DIM
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitDim(s *ast.DimStatement) {
	for _, d := range s.Declarations {
		name := g.declName(d)
		once := len(d.Dimensions) > 0 && g.isStatic(name)
		if once { // a static array keeps its elements
			g.writeLinef("if %s == nil {", name)
			g.indent++
		}
		if len(d.Dimensions) == 0 {
			// Scalar declaration.
			goT := g.goTypeForDecl(d)
			if !g.declared[name] {
				g.writeLinef("var %s %s", name, goT)
			}
			g.declared[name] = true
		} else if len(d.Dimensions) == 1 {
			// 1-D array.
			goT := g.declElemType(d)
			uppers, done := g.dimUppers(name, d)
			offset := g.boundsOf(name).offset(0, "-")
			if g.declared[name] {
				// Variable already hoisted; use assignment instead of short declaration.
				g.writeLinef("%s = make([]%s, int(%s)+1%s)", name, goT, uppers[0], offset)
			} else {
				g.writeLinef("%s := make([]%s, int(%s)+1%s)", name, goT, uppers[0], offset)
			}
			done()
			g.declared[name] = true
			g.arrayDims[name] = 1
		} else {
			// Multi-dimensional: emit slice-of-slices with nested init loops.
			g.emitMultiDimArray(name, d)
		}
		g.fixDecl(name, d)
		if once {
			g.indent--
			g.writeLine("}")
		}
	}
}

// emitMultiDimArray emits a multi-dimensional array as nested slices.
// For example, DIM A(10, 20) becomes:
//
//	A := make([][]float32, 11)
//	for i_ := range A { A[i_] = make([]float32, 21) }
//
// DIM B(5, 10, 3) becomes:
//
//	B := make([][][]float32, 6)
//	for i_ := range B { B[i_] = make([][]float32, 11); for j_ := range B[i_] { B[i_][j_] = make([]float32, 4) } }
func (g *CodeGenerator) emitMultiDimArray(name string, d ast.DimDecl) {
	ndim := len(d.Dimensions)
	goT := g.declElemType(d)

	// Build the slice-of-slices type prefix: e.g. "[][]" for 2D, "[][][]" for 3D.
	slicePrefix := strings.Repeat("[]", ndim)

	// Outermost make: e.g. make([][]float32, 11)
	uppers, done := g.dimUppers(name, d)
	defer done()
	bounds := g.boundsOf(name)
	outerType := slicePrefix + goT // e.g. "[][][]float32" for 3D — but outermost make uses "[]" of inner type
	// Actually the outermost make type is slicePrefix + goT but we need the full nesting.
	// For 2D: make([][]float32, N)  — the outer type is [][]float32
	// For 3D: make([][][]float32, N)
	assign := ":="
	if g.declared[name] {
		assign = "="
	}
	g.writeLinef("%s %s make(%s, int(%s)+1%s)", name, assign, outerType, uppers[0], bounds.offset(0, "-"))
	g.declared[name] = true
	g.arrayDims[name] = ndim

	// Now emit the nested initialization loops.
	// For 2D (dims=[d0, d1]):
	//   for i_ := range A { A[i_] = make([]float32, int(d1)+1) }
	// For 3D (dims=[d0, d1, d2]):
	//   for i_ := range A { A[i_] = make([][]float32, int(d1)+1); for j_ := range A[i_] { A[i_][j_] = make([]float32, int(d2)+1) } }
	loopVars := []string{"i_", "j_", "k_", "l_", "m_"}
	if ndim-1 > len(loopVars) {
		// Fallback for very high dimensions (unlikely in BASIC).
		for extra := len(loopVars); extra < ndim-1; extra++ {
			loopVars = append(loopVars, fmt.Sprintf("idx%d_", extra))
		}
	}

	// Build a single line with nested for loops.
	var line strings.Builder
	for dim := 1; dim < ndim; dim++ {
		lv := loopVars[dim-1]

		// Build the accessor chain: A[i_][j_]...
		accessor := name
		for dd := 0; dd < dim; dd++ {
			accessor += fmt.Sprintf("[%s]", loopVars[dd])
		}

		// The range target is the parent: A (for dim=1), A[i_] (for dim=2), etc.
		rangeTarget := name
		for dd := 0; dd < dim-1; dd++ {
			rangeTarget += fmt.Sprintf("[%s]", loopVars[dd])
		}

		// The make type: remaining []'s + goT
		remainingSlices := strings.Repeat("[]", ndim-dim)
		makeType := remainingSlices + goT

		if dim > 1 {
			line.WriteString("; ")
		}
		line.WriteString(fmt.Sprintf("for %s := range %s { %s = make(%s, int(%s)+1%s)", lv, rangeTarget, accessor, makeType, uppers[dim], bounds.offset(dim, "-")))
	}
	// Close all the braces.
	for dim := ndim - 1; dim >= 1; dim-- {
		line.WriteString(" }")
	}

	g.writeLine(line.String())
}

func (g *CodeGenerator) emitRedim(s *ast.RedimStatement) {
	for _, d := range s.Declarations {
		name := g.declName(d)
		if len(d.Dimensions) > 0 {
			g.use(name, g.goTypeForDim(d))
		}
		if len(d.Dimensions) == 1 {
			goT := g.declElemType(d)
			uppers, done := g.dimUppers(name, d)
			g.writeLinef("%s = make([]%s, int(%s)+1%s) // REDIM", name, goT, uppers[0], g.boundsOf(name).offset(0, "-"))
			done()
			g.arrayDims[name] = 1
		} else if len(d.Dimensions) > 1 {
			// Multi-dimensional REDIM: reuse the same slice-of-slices emitter.
			g.emitMultiDimArray(name, d)
		}
		g.fixDecl(name, d)
	}
}

// ---------------------------------------------------------------------------
// READ / INPUT from stdin
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitRead(s *ast.ReadStatement) {
	// INPUT statement: read from stdin.
	if s.IsInput {
		g.emitInputFromStdin(s)
		return
	}

	// DATA READ: read from the compile-time data pool.
	for _, v := range s.Variables {
		varExpr := g.emitExpr(v)

		// Determine the Go type from the variable expression.
		goT := ""
		isStr := false
		switch vt := v.(type) {
		case *ast.Identifier:
			goT = g.scalarType(vt.Name + vt.TypeSuffix)
		case *ast.ArrayAccess:
			goT = g.arrayElemType(vt.Name + vt.TypeSuffix)
		case *ast.FieldAccessExpression:
			goT = g.goTypeForExpr(vt)
		}
		isStr = goT == "string"

		if goT == "" {
			// Unknown target — discard (should not happen in practice).
			g.writeLinef("_ = rt.NextData(dataPool, dataIdx); dataIdx++ // READ into %s", varExpr)
			continue
		}

		// The position moves after the store: a READ that fails takes the same
		// item again after RESUME. The target is evaluated first, because its
		// index can call a function with a READ.
		var val string
		if isStr {
			val = g.fixValue(v, "fmt.Sprint(rt.NextData(dataPool, dataIdx))")
		} else {
			conv := goT // an INTEGER or LONG is rounded and checked, see convertTo
			switch goT {
			case "int16":
				conv = "rt.ToInt16"
			case "int32":
				conv = "rt.ToInt32"
			}
			val = conv + "(rt.DataNumber(rt.NextData(dataPool, dataIdx)))"
		}
		g.writeLinef("{ p_ := &%s; *p_ = %s; dataIdx++ }", varExpr, val)
	}
}

// emitInputFromStdin emits stdin-reading code for INPUT and LINE INPUT statements.
// INPUT reads a comma-separated line from stdin; LINE INPUT reads the whole line.
func (g *CodeGenerator) emitInputFromStdin(s *ast.ReadStatement) {
	for _, v := range s.Variables {
		if ident, ok := v.(*ast.Identifier); ok {
			name := mangleName(ident.Name + ident.TypeSuffix)
			if !g.declared[name] {
				g.writeLinef("var %s %s", name, g.goTypeForIdent(ident.Name+ident.TypeSuffix))
				g.declared[name] = true
			}
		}
	}

	if s.IsLineInput {
		if len(s.Variables) != 1 {
			g.fail(s.Pos().Line, "LINE INPUT requires one string variable")
			return
		}
		g.writeLine("{")
		g.indent++
		fn := "InputPrompt"
		if s.StayOnLine {
			fn = "InputPromptStay"
		}
		g.writeLinef("line_, err_ := rt.%s(%q)", fn, s.Prompt)
		g.emitErrCheck()
		g.writeLinef("%s = %s", g.emitExpr(s.Variables[0]), g.fixValue(s.Variables[0], "line_"))
		g.indent--
		g.writeLine("}")
		return
	}

	prompt := s.Prompt
	if !s.NoQuestion {
		prompt += "? "
	}
	args := []string{fmt.Sprintf("%q", prompt)}
	for _, v := range s.Variables {
		if aa, ok := v.(*ast.ArrayAccess); ok {
			// Only the type is needed. The index may depend on a variable
			// that this statement reads: INPUT I, A(I).
			args = append(args, g.arrayName(aa.Name+aa.TypeSuffix))
		} else if fa, ok := v.(*ast.FieldAccessExpression); ok {
			args = append(args, zeroOf(g.goTypeForExpr(fa))) // also INPUT I, R(I).N
		} else {
			args = append(args, g.emitExpr(v))
		}
	}
	g.writeLine("{")
	g.indent++
	fn := "InputSplitLine"
	if s.StayOnLine {
		fn = "InputSplitLineStay"
	}
	g.writeLinef("parts_, err_ := rt.%s(%s)", fn, strings.Join(args, ", "))
	g.emitErrCheck()
	for i, v := range s.Variables {
		g.emitChecked(fmt.Sprintf("rt.StoreInput(&%s, %s)", g.emitExpr(v), g.fixValue(v, fmt.Sprintf("parts_[%d]", i))))
	}
	g.indent--
	g.writeLine("}")
}

// ---------------------------------------------------------------------------
// SUB / FUNCTION / DEF FN – top-level declarations
//
// emitTopLevelDecl() is a second visitor entry point used exclusively for
// procedure-level constructs.  In BASIC, SUB and FUNCTION blocks can appear
// anywhere in the source file, but in Go they must be top-level declarations
// outside of any other function.
//
// The strategy is to redirect writes from the main buffer (g.buf) to a
// separate buffer (g.funcBuf) while walking the procedure body.  After the
// entire program has been processed, funcBuf is appended to the output after
// the closing brace of main(), producing valid Go.
//
// emitSubDecl / emitFuncDecl temporarily swap g.buf with a fresh buffer so
// that nested emitStatement() calls still write through the same pointer,
// then move the result into funcBuf.  The indent counter is also saved and
// restored so indentation inside the procedure body starts at level 1.
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitTopLevelDecl(stmt ast.Statement) {
	switch s := stmt.(type) {
	case *ast.SubDeclaration:
		g.emitSubDecl(s)
	case *ast.FunctionDeclaration:
		g.emitFuncDecl(s)
	case *ast.DefFnDeclaration:
		g.emitDefFn(s)
	}
}

func (g *CodeGenerator) emitSubDecl(s *ast.SubDeclaration) {
	if s.IsForward {
		return
	}
	name := mangleName(s.Name)
	byRef := g.byRef[strings.ToUpper(s.Name)]
	params := g.emitParams(s.Params, byRef)
	start := g.funcBuf.Len()
	g.funcWriteLinef(0, "func %s(%s) {", name, params)
	g.funcBuf.WriteString(g.arrayRefCode(s.Params))
	// Save and restore state — including the declared map so SUBs get their own scope.
	origBuf := g.buf
	origIndent := g.indent
	origDeclared := g.declared
	origInSub := g.inSubOrFunc
	origParamsByRef := g.paramsByRef
	defer g.setResultVar("", "", "")()
	g.buf = bytes.Buffer{}
	g.indent = 1
	g.inSubOrFunc = true
	g.paramsByRef = byRef
	// Fresh declared map for the SUB scope. Pre-populate with:
	// - shared/package-level variables (already declared at package level)
	// - parameters
	origVars := g.saveScope()
	origHoistedVars := g.hoistedVars
	origHoistedSet := g.hoistedSet
	origHoistedTypes := g.hoistedTypes
	g.declared = make(map[string]bool)
	g.hoistedVars = nil
	g.hoistedSet = make(map[string]bool)
	g.hoistedTypes = make(map[string]string)
	g.enterScope(s.Params, s.Body)
	g.reserveConsts(s.Body)
	// Hoist variables used in the SUB body to the top of the function.
	g.collectMainVariables(s.Body)
	for _, hv := range g.hoistedVars {
		g.declared[hv.name] = true
	}
	g.procParams, g.procBody = s.Params, s.Body
	g.emitBody(s.Body)
	g.procParams, g.procBody = nil, nil
	g.funcBuf.WriteString(g.localDecls())
	statics := g.varDecls(true)
	g.funcBuf.Write(g.bodyCode())
	g.buf = origBuf
	g.indent = origIndent
	g.declared = origDeclared
	g.hoistedVars = origHoistedVars
	g.hoistedSet = origHoistedSet
	g.hoistedTypes = origHoistedTypes
	g.inSubOrFunc = origInSub
	g.paramsByRef = origParamsByRef
	g.restoreScope(origVars)
	g.funcWriteLine(0, "}")
	g.funcWriteLine(0, "")
	g.wrapStatics(start, name, "("+params+")", statics)
}

// setResultVar starts the scope of a function result (all empty in a SUB) and
// returns the function that restores the old values.
func (g *CodeGenerator) setResultVar(funcName, retVar, retType string) (restore func()) {
	oldName, oldVar, oldType := g.curFuncName, g.funcRetVar, g.funcRetType
	g.curFuncName, g.funcRetVar, g.funcRetType = funcName, retVar, retType
	return func() { g.curFuncName, g.funcRetVar, g.funcRetType = oldName, oldVar, oldType }
}

// reserveFuncName keeps the function's own name out of the local variables: a
// variable with that name would hide the Go function.
func (g *CodeGenerator) reserveFuncName(name string) {
	for _, n := range []string{name, strings.TrimRight(name, "%&!#$")} {
		g.declared[mangleName(n)] = true
		g.hoistedSet[mangleName(n)] = true
	}
}

func (g *CodeGenerator) emitFuncDecl(s *ast.FunctionDeclaration) {
	if s.IsForward {
		return
	}
	name := mangleName(s.Name)
	byRef := g.byRef[strings.ToUpper(s.Name)]
	params := g.emitParams(s.Params, byRef)
	retType := g.goTypeForReturnType(s.ReturnType, s.Name)
	retVar := "ret_" + name
	defer g.setResultVar(s.Name, retVar, retType)()

	start := g.funcBuf.Len()
	g.funcWriteLinef(0, "func %s(%s) %s {", name, params, retType)
	g.funcWriteLinef(1, "var %s %s", retVar, retType)
	g.funcBuf.WriteString(g.arrayRefCode(s.Params))

	// Save and restore state — including the declared map so FUNCTIONs get their own scope.
	origBuf := g.buf
	origIndent := g.indent
	origDeclared := g.declared
	origInSub := g.inSubOrFunc
	origParamsByRef := g.paramsByRef
	g.buf = bytes.Buffer{}
	g.indent = 1
	g.inSubOrFunc = true
	g.paramsByRef = byRef
	// Fresh declared map for the FUNCTION scope. Pre-populate with:
	// - shared/package-level variables (already declared at package level)
	// - parameters
	// - the function's own name (stands for the result variable declared above)
	origVars := g.saveScope()
	origHoistedVars := g.hoistedVars
	origHoistedSet := g.hoistedSet
	origHoistedTypes := g.hoistedTypes
	g.declared = make(map[string]bool)
	g.hoistedVars = nil
	g.hoistedSet = make(map[string]bool)
	g.hoistedTypes = make(map[string]string)
	g.enterScope(s.Params, s.Body)
	g.reserveFuncName(s.Name)
	g.reserveConsts(s.Body)
	// Hoist variables used in the FUNCTION body to the top of the function.
	g.collectMainVariables(s.Body)
	for _, hv := range g.hoistedVars {
		g.declared[hv.name] = true
	}
	g.procParams, g.procBody = s.Params, s.Body
	g.emitBody(s.Body)
	g.procParams, g.procBody = nil, nil
	g.funcBuf.WriteString(g.localDecls())
	statics := g.varDecls(true)
	g.funcBuf.Write(g.bodyCode())
	g.buf = origBuf
	g.indent = origIndent
	g.declared = origDeclared
	g.hoistedVars = origHoistedVars
	g.hoistedSet = origHoistedSet
	g.hoistedTypes = origHoistedTypes
	g.inSubOrFunc = origInSub
	g.paramsByRef = origParamsByRef
	g.restoreScope(origVars)

	g.funcWriteLinef(1, "return %s", retVar)
	g.funcWriteLine(0, "}")
	g.funcWriteLine(0, "")
	g.wrapStatics(start, name, "("+params+") "+retType, statics)
}

func (g *CodeGenerator) emitDefFn(s *ast.DefFnDeclaration) {
	// The parser stores "FNname" in s.Name for both "DEF FNname" and "DEF FN
	// name", and builds a FunctionCall with that name at the call site.  Only
	// an AST built in another way has a name without FN; it is called through
	// emitFnCallExpression, which adds the prefix "fn_".
	var name string
	if strings.HasPrefix(strings.ToUpper(s.Name), "FN") {
		name = mangleName(s.Name)
	} else {
		name = "fn_" + mangleName(s.Name)
	}
	params := g.emitParams(s.Params, nil)
	retType := g.goTypeForIdent(s.Name)

	retVar := "ret_" + name

	start := g.funcBuf.Len()
	g.funcWriteLinef(0, "func %s(%s) %s {", name, params, retType)
	if s.SingleLineExpr == nil {
		defer g.setResultVar(s.Name, retVar, retType)()
		g.funcWriteLinef(1, "var %s %s", retVar, retType)
	}
	g.funcBuf.WriteString(g.arrayRefCode(s.Params))

	origBuf := g.buf
	origIndent := g.indent
	origInDefFn := g.inDefFn
	origDeclared := g.declared
	origHoistedVars := g.hoistedVars
	origHoistedSet := g.hoistedSet
	origHoistedTypes := g.hoistedTypes
	g.buf = bytes.Buffer{}
	g.indent = 1
	g.inDefFn = s.SingleLineExpr == nil
	// Use a fresh declared map so that variables hoisted in main() are not
	// treated as already-declared inside this DEF FN body.  Each DEF FN
	// function has its own local scope in Go.
	g.declared = make(map[string]bool)
	g.hoistedVars = nil
	g.hoistedSet = make(map[string]bool)
	g.hoistedTypes = make(map[string]string)
	// Pre-seed with parameter names so we don't redeclare them.
	origVars := g.saveScope()
	g.enterScope(s.Params, s.Body)
	if s.SingleLineExpr != nil {
		g.writeLinef("return %s", g.convertTo(retType, g.emitExpr(s.SingleLineExpr), s.SingleLineExpr))
	} else {
		g.reserveFuncName(s.Name)
		g.reserveConsts(s.Body)
		// Hoist variables used in the body to the top of the function so they
		// are visible across all branches (e.g. SELECT CASE).
		g.collectMainVariables(s.Body)
		for _, hv := range g.hoistedVars {
			g.declared[hv.name] = true
		}
		g.emitBody(s.Body)
	}
	g.funcBuf.WriteString(g.localDecls())
	statics := g.varDecls(true)
	g.funcBuf.Write(g.bodyCode())
	g.buf = origBuf
	g.indent = origIndent
	g.inDefFn = origInDefFn
	g.declared = origDeclared
	g.hoistedVars = origHoistedVars
	g.hoistedSet = origHoistedSet
	g.hoistedTypes = origHoistedTypes
	g.restoreScope(origVars)

	if s.SingleLineExpr == nil {
		g.funcWriteLinef(1, "return %s", retVar)
	}
	g.funcWriteLine(0, "}")
	g.funcWriteLine(0, "")
	g.wrapStatics(start, name, "("+params+") "+retType, statics)
}
func (g *CodeGenerator) emitParams(params []ast.Parameter, byRef map[string]bool) string {
	parts := make([]string, 0, len(params))
	for i, p := range params {
		ref, ptr := "", ""
		if g.isArrayRef(&params[i]) {
			ref, ptr = "_ref", "*" // see arrayref.go
		}
		name := mangleName(p.Name)
		goT := g.goTypeForParamType(p.Type, p.Name)
		if p.IsArray {
			name = g.arrayName(p.Name)
			goT = ptr + strings.Repeat("[]", g.paramDims(&params[i])) + goT
		} else if byRef[name] {
			goT = "*" + goT
		}
		parts = append(parts, fmt.Sprintf("%s%s %s", name, ref, goT))
		if p.IsArray && g.passBounds {
			parts = append(parts, fmt.Sprintf("%s_lower%s %s[%d]int", name, ref, ptr, g.paramDims(&params[i])))
		}
	}
	return strings.Join(parts, ", ")
}
