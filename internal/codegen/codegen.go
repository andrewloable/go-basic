// Package codegen implements Phase 4 of the go-basic compiler pipeline:
// code generation — the final transformation from an Abstract Syntax Tree (AST)
// into executable target code.
//
// # Compilation pipeline recap
//
//	Source text
//	    │  Phase 1: Lexer  (text → token stream)
//	    ▼
//	Token stream
//	    │  Phase 2: Parser (tokens → AST)
//	    ▼
//	AST
//	    │  Phase 3: Semantic analysis (type inference, symbol table)
//	    ▼
//	Annotated AST
//	    │  Phase 4: Code generation  ← YOU ARE HERE
//	    ▼
//	Target source (Go)
//
// # This is a transpiler, not a native-code compiler
//
// Rather than emitting machine code or bytecode, this package emits Go source
// code that can then be compiled by the standard Go toolchain.  The strategy
// trades raw performance for simplicity and portability: every BASIC construct
// maps to an equivalent Go construct, and anything without a direct mapping
// falls back to a helper in the runtime package.
//
// # Tree-walking code generation
//
// The dominant pattern here is tree walking (also called a "recursive descent
// emitter").  Starting from the root ast.Program node, we iterate over every
// statement and call emitStatement(), which dispatches on the concrete node
// type using a Go type-switch.  Expression nodes are handled analogously by
// emitExpr().  Each handler directly writes Go source text into a bytes.Buffer.
//
// This is the simplest possible code-generation strategy and is sufficient for
// a transpiler.  A production compiler targeting native code would instead
// lower the AST to an intermediate representation (IR) such as SSA or LLVM IR
// before performing register allocation and instruction selection.
//
// # Name mangling
//
// BASIC variable names cannot be used as-is in Go for two reasons:
//
//  1. Type-sigil suffixes: BASIC uses trailing characters to encode type
//     information.  "X%" is an integer, "S$" is a string, "D#" is a double.
//     These characters are not legal in Go identifiers, so they are replaced
//     with readable suffixes: _pct, _str, _dbl, etc.
//
//  2. Keyword conflicts: Many common BASIC names ("return", "for", "type",
//     "string", …) are reserved words in Go.  The mangler detects these and
//     prepends "b_" so they remain valid identifiers without colliding.
//
// The mangleName() function handles both cases.  All references to a variable
// — declarations, reads, and writes — go through the same mangler, so output
// is consistent throughout the generated file.
//
// # Structure of the generated Go file
//
// The assembler (the second half of Generate()) stitches sections together in
// a fixed order:
//
//  1. "package main" declaration.
//  2. import block — only imports that were actually needed are emitted. The
//     window and the sound of the runtime are packages of their own; see
//     deviceUse.
//  3. Blank-identifier suppression lines (var _ = fmt.Sprintf, etc.) so the
//     file compiles even when an import is referenced only by a TODO stub.
//  4. Package-level variables — the SHARED variables, the random numbers, the
//     error state, the open files, and the DATA pool with its read position:
//     procedures use them too.
//  5. func main() — only calls rt.RunMain(basicMain), because the window needs
//     the main thread.
//  6. func basicMain() { … } — contains all top-level BASIC statements in source
//     order, after the declarations of their variables.
//  7. SUB / FUNCTION / DEF FN declarations — collected in a separate funcBuf
//     during the walk and appended after basicMain().
package codegen

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/semantic"
)

// ---------------------------------------------------------------------------
// CodeGenerator transpiles a Turbo BASIC AST into compilable Go source code.
// ---------------------------------------------------------------------------

// CodeGenerator holds all state needed while walking the AST and emitting Go.
//
// # TUTORIAL — Generator state
//
// A code generator is essentially a stateful tree visitor. As it walks the AST
// it accumulates information that influences how later nodes should be emitted.
// Keeping this state in a struct (rather than global variables) makes the
// generator re-entrant and testable. Key fields explained:
//
//	buf         — The primary output buffer. Statement emitters write Go source
//	              text here incrementally. Think of it as a "virtual pen" that
//	              moves forward-only through the output file.
//
//	indent      — Current indentation level. Incremented when entering a block
//	              (if/for/while) and decremented on exit, so child statements
//	              are indented correctly without any caller needing to track it.
//
//	table       — The symbol table produced by Phase 3 (semantic analysis).
//	              The generator consults it to look up the type of every
//	              variable so it can emit the correct Go type cast. Without
//	              this, the generator would have to re-infer types from scratch.
//
//	imports     — Tracks which Go packages are actually used. A production Go
//	              file must not import packages it doesn't use (the compiler
//	              rejects it). This set lets Generate() emit only the imports
//	              that are genuinely needed.
//
//	declared    — Tracks which Go variable names have already had a "var"
//	              declaration emitted. BASIC programs declare variables
//	              implicitly on first use; the generator must emit a Go "var"
//	              only on the first occurrence to avoid "declared but not used"
//	              or "redeclared" errors.
//
//	tempCount   — Monotonically-increasing counter for generating unique temp
//	              names (end_0, step_0, end_1, step_1, …). Multiple FOR loops
//	              in the same scope each need their own temp variables.
//
//	labelMap    — Set of all labels/line-numbers defined in the source, built
//	              in the pre-pass. Go treats unused labels as compile errors, so
//	              this is cross-referenced with referencedLabels to decide which
//	              labels to actually emit.
//
//	referencedLabels — Set of labels that are the target of at least one GOTO,
//	              ON ERROR GOTO, etc. Only these labels are emitted in
//	              the generated Go; the rest are suppressed to avoid unused-label
//	              compile errors.
//
//	dataPool    — All DATA statement values collected in order. BASIC's READ
//	              statement consumes values from this pool sequentially. It
//	              becomes the package-level variable dataPool, which READ in a
//	              procedure uses too.
//
//	funcBuf     — A secondary output buffer that collects SUB and FUNCTION
//	              declarations. These are appended after the closing brace of
//	              basicMain(), producing the correct Go file structure where
//	              functions appear at package level rather than nested inside it.
type CodeGenerator struct {
	program          *ast.Program
	window, sound    bool // see deviceUse
	table            *semantic.SymbolTable
	buf              bytes.Buffer
	indent           int
	imports          map[string]bool  // track needed imports
	declared         map[string]bool  // track declared variables (mangled names)
	tempCount        int              // temp variable counter
	labelMap         map[string]bool  // labels that exist (defined in source)
	referencedLabels map[string]bool  // labels that are targeted by GOTO
	dataPool         []ast.Expression // DATA values
	dataLabelMap     map[string]int   // label name → index into dataPool

	// funcBuf collects SUB/FUNCTION declarations to emit outside basicMain().
	funcBuf bytes.Buffer

	// needRng tracks whether the rng variable is needed.
	needRng bool

	// needErrState tracks whether the errState variable is needed (for ERR builtin).
	needErrState bool

	// hasRead tracks whether any DATA READ statements exist (to emit dataPool).
	hasRead bool

	// needFileManager tracks whether the fm *rt.FileManager variable is needed.
	needFileManager bool

	// inDefFn is true while emitting the body of a multi-line DEF FN.
	inDefFn bool

	// hoistedVars collects variable declarations to hoist to the top of basicMain()
	// to avoid goto-over-declaration errors in Go. Each entry is {mangledName, goType}.
	hoistedVars []hoistedVar
	// hoistedSet tracks which mangled names have been added to hoistedVars.
	hoistedSet map[string]bool
	// hoistedTypes maps mangled name → Go type for all hoisted variables.
	// Used by emitLet to cast assignments to the correct type when the symbol
	// table's type inference doesn't match the DIM/AS declaration type.
	hoistedTypes map[string]string

	// sharedVars tracks mangled names of variables declared SHARED in any SUB/FUNCTION.
	// These variables are emitted as package-level var declarations.
	sharedVars map[string]bool
	// packageVars collects package-level variable declarations for SHARED variables.
	packageVars []hoistedVar
	// packageVarSet tracks which mangled names have been added to packageVars.
	packageVarSet map[string]bool
	// loops holds the enclosing loops of the statement being emitted, innermost last.
	loops []loopCtx
	// inSubOrFunc is true while emitting the body of a SUB or FUNCTION.
	inSubOrFunc bool
	// funcRetVar is the Go result variable of the FUNCTION or multi-line DEF FN
	// being emitted, or "". funcRetType is its Go type and curFuncName the BASIC
	// name of the function, e.g. "FIB%".
	funcRetVar  string
	funcRetType string
	curFuncName string
	// callsSelf is set in a FUNCTION without parameters: there its own name in an
	// expression is a call. storing has the names that the statement being emitted
	// stores into; they are the result variable.
	callsSelf bool
	storing   map[ast.Expression]bool

	// arrayDims tracks the number of dimensions for each array (by mangled name).
	// Used by emitArrayAccess and emitArrayAssignment to emit the correct
	// number of index brackets for multi-dimensional arrays.
	arrayDims map[string]int

	// handlers describes the ON ERROR GOTO handlers of the program; nil if there
	// are none. trapping is true while statements are emitted whose errors go to
	// a handler. See emit_onerror.go.
	handlers *handlerSet

	lastLine int  // the last line number that was emitted in this Go function
	hasField bool // the program contains FIELD
	trapping bool

	// subFuncNames holds the upper-cased names of all SUB and FUNCTION
	// declarations in the program.  Used by collectMainVariables to skip
	// hoisting variables whose name shadows a SUB/FUNCTION name.
	subFuncNames map[string]bool

	// constNames tracks mangled names of the CONST declarations of the main
	// program. They are package-level variables that get their values before
	// the first statement; see mainConsts.
	constNames map[string]bool
	// lengths are the n of STRING * n of the main program that are no literals;
	// see mainLength.
	lengths []ast.Expression

	// procParams and procBody belong to the SUB or FUNCTION being emitted; nil
	// in the main program. findDecl looks up declared types in them.
	procParams []ast.Parameter
	procBody   []ast.Statement
	// decls holds the result of declsOf, by the first statement of the body.
	decls map[*ast.Statement]map[declKey]ast.DimDecl
	// procStmts is the result of procedures, or nil.
	procStmts []ast.Statement

	// paramsByRef maps mangled parameter names to true when the parameter
	// should be passed by reference (pointer) because it is assigned to
	// inside the SUB/FUNCTION body and not marked BYVAL.
	paramsByRef map[string]bool
	// byRef holds the paramsByRef of every SUB and FUNCTION, by upper-cased name.
	byRef map[string]map[string]bool
	// arrayParams describes the array parameters, and paramsOf holds the
	// parameters of every procedure by upper-cased name; see arrayref.go.
	arrayParams map[*ast.Parameter]*arrayParam
	paramsOf    map[string][]ast.Parameter
	// arrayPtrs holds the Go names of the array parameters of the current
	// procedure that are pointers.
	arrayPtrs map[string]bool

	// arrays and scalars describe how the program uses each mangled name; see
	// variables.go.
	arrays  map[string]*arrayUse
	scalars map[string]bool
	// autoArrays are the arrays of the current Go function that need the
	// implicit bounds 0 to 10.
	autoArrays []autoArray
	// sharedBounds and localBounds describe the bounds of the package-level
	// arrays and of the arrays of the current Go function; see bounds.go.
	sharedBounds, localBounds map[string]*arrayBounds
	// passBounds is true if a DIM or REDIM has another lower bound than OPTION BASE.
	passBounds bool
	// mainOnly holds the package-level variables that a SUB or FUNCTION sees
	// only if it names them in SHARED.
	mainOnly map[string]bool
	// procShared and procLocal hold the names in the SHARED and LOCAL
	// statements of the procedure being emitted.
	procShared, procLocal map[string]bool
	// procStatic tells for the names in STATIC (true) and LOCAL (false)
	// statements of the procedure whether they keep their value between calls.
	// The entry "" is for all other variables: SUB name STATIC.
	procStatic map[string]bool

	// changed holds the variables that the calls in the expression being emitted
	// can change, and procChanges those that each procedure changes; see order.go.
	changed     map[string]bool
	procChanges map[string]map[string]bool
	// procStores holds all variables, parameters and arrays that the statements of
	// each procedure change, also through a call.
	procStores map[string]map[string]bool
	// mainStores holds the variables that the main program, so also the code of
	// ON ERROR, can change.
	mainStores map[string]bool

	// gosubs holds the GOSUB closures of the Go function being emitted.
	gosubs *gosubScope

	// err is the first error found while emitting; Generate returns it.
	err error
}

// hoistedVar represents a variable declaration to be hoisted to the top of basicMain().
type hoistedVar struct {
	name string // mangled Go name
	typ  string // Go type (e.g. "float32", "string")
}

// New creates a fresh CodeGenerator ready for use.
func New() *CodeGenerator {
	return &CodeGenerator{
		imports:          make(map[string]bool),
		declared:         make(map[string]bool),
		labelMap:         make(map[string]bool),
		referencedLabels: make(map[string]bool),
		dataLabelMap:     make(map[string]int),
		hoistedSet:       make(map[string]bool),
		hoistedTypes:     make(map[string]string),
		sharedVars:       make(map[string]bool),
		packageVarSet:    make(map[string]bool),
		arrayDims:        make(map[string]int),
		subFuncNames:     make(map[string]bool),
		constNames:       make(map[string]bool),
		paramsByRef:      make(map[string]bool),
		arrays:           make(map[string]*arrayUse),
		scalars:          make(map[string]bool),
		mainOnly:         make(map[string]bool),
	}
}

// Generate is the main entry point.  It walks the AST, emits Go code, and
// returns the fully-formed Go source string (or an error).
//
// # TUTORIAL — Top-level code emission strategy
//
// Generate() orchestrates three distinct phases:
//
//  1. Pre-passes (information gathering)
//     Before any Go code is written, the generator scans the entire AST to
//     build maps it will need during emission:
//     - collectLabelsAndData: finds all label definitions, GOTO targets, and
//     DATA values. This is necessary because GOTO can jump forward — the
//     target label may appear after the GOTO in the source.
//     - collectSharedVars: finds SHARED declarations inside SUBs/FUNCTIONs so
//     those variables can be promoted to package-level.
//     - collectMainVariables: hoists all variable
//     declarations to the top of basicMain() to avoid Go's "goto jumps over
//     variable declaration" compile error.
//
//  2. Body emission
//     The generator iterates program.Statements and calls emitStatement() for
//     each one. SUB/FUNCTION declarations are routed to funcBuf instead of the
//     main buffer. This single-pass walk relies on the pre-pass data being
//     complete before it starts.
//
//  3. Assembly
//     The final output is assembled from separate pieces in the correct order:
//     "package main" → imports → suppress-unused helpers → package-level vars →
//     DATA pool → main() → basicMain() { variables + body } → SUB/FUNCTION
//     declarations.
//
// This three-phase structure is a common pattern in transpilers: gather
// information first, emit second, assemble third.
func (g *CodeGenerator) Generate(program *ast.Program, table *semantic.SymbolTable) (string, error) {
	g.program = program
	g.table = table
	g.window, g.sound = deviceUse(program)

	// Pre-pass: collect labels & DATA values.
	g.collectLabelsAndData(program.Statements)

	// Pre-pass: collect all SUB/FUNCTION names so collectMainVariables can
	// skip hoisting variables that shadow SUB/FUNCTION names.
	for _, stmt := range program.Statements {
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			g.subFuncNames[strings.ToUpper(s.Name)] = true
		case *ast.FunctionDeclaration:
			g.subFuncNames[strings.ToUpper(s.Name)] = true
			// Also add without type suffix (e.g., "CalcDelay!" → "CALCDELAY")
			// so collectMainVariables can match identifiers that lack the suffix.
			if len(s.Name) > 0 {
				if last := s.Name[len(s.Name)-1]; last == '%' || last == '$' || last == '!' || last == '#' || last == '&' {
					g.subFuncNames[strings.ToUpper(s.Name[:len(s.Name)-1])] = true
				}
			}
		case *ast.DefFnDeclaration:
			g.subFuncNames[strings.ToUpper(s.Name)] = true
			// Also add without type suffix (e.g., "FNFactorial#" → "FNFACTORIAL")
			// so collectMainVariables can match LetStatement names that store
			// the suffix separately in Name.TypeSuffix.
			base := s.Name
			if len(base) > 0 {
				if last := base[len(base)-1]; last == '%' || last == '$' || last == '!' || last == '#' || last == '&' {
					g.subFuncNames[strings.ToUpper(base[:len(base)-1])] = true
				}
			}
		}
	}

	// Pre-pass: find the names that are used as arrays and as scalars.
	g.collectUsage(program)
	g.collectByRef(program)
	g.collectArrayParams(program)

	// Pre-pass: collect SHARED variables from SUB/FUNCTION bodies.
	// These will be emitted as package-level var declarations.
	g.collectSharedVars(program.Statements)

	// Pre-pass: collect top-level CONST statements and DIM SHARED variables.
	// These are accessible from SUB/FUNCTION bodies, so they must be package-level.
	g.collectConstants(program.Statements)
	g.collectDefFnGlobals(program.Statements)
	g.collectAliases(program)
	g.collectSharedBounds()
	g.collectLocalBounds(nil, program.Statements)

	// Pre-populate declared map for shared/package-level variables so they
	// are not re-declared inside basicMain().
	for _, pv := range g.packageVars {
		g.declared[pv.name] = true
	}

	// Always hoist main-level variables to the top of basicMain() so that:
	//   1. No goto can jump over a variable declaration (goto-over-declaration error).
	//   2. Variables declared inside one loop body are visible in sibling loops.
	mainStmts := make([]ast.Statement, 0, len(program.Statements))
	for _, stmt := range program.Statements {
		switch stmt.(type) {
		case *ast.SubDeclaration, *ast.FunctionDeclaration:
			continue
		}
		mainStmts = append(mainStmts, stmt)
	}
	g.collectMainVariables(mainStmts)

	// Pre-populate declared map so emitLet/emitFor/etc. use assignment form.
	for _, hv := range g.hoistedVars {
		g.declared[hv.name] = true
	}

	// ---- Emit main body into g.buf ----
	g.indent = 1
	walkNodes(program.Statements, func(n any) bool {
		_, isField := n.(*ast.FieldStatement)
		g.hasField = g.hasField || isField
		return !g.hasField
	})
	g.collectHandlers(program.Statements)
	g.emitBody(program.Statements)
	consts := g.mainConsts()
	if g.err != nil {
		return "", g.err
	}

	// ---- Assemble final output ----
	var out bytes.Buffer

	out.WriteString("package main\n\n")

	// Always import fmt (used by almost every BASIC program).
	g.imports["fmt"] = true

	// If we have DATA statements or READ statements, we need the data pool infrastructure.
	hasData := len(g.dataPool) > 0 || g.hasRead

	// Build import block.
	out.WriteString("import (\n")
	for _, imp := range []string{"fmt", "os"} {
		if g.imports[imp] {
			out.WriteString("\t\"" + imp + "\"\n")
		}
	}
	out.WriteString("\n")
	out.WriteString("\trt \"github.com/andrewloable/go-basic/runtime\"\n")
	if g.sound {
		out.WriteString("\t_ \"github.com/andrewloable/go-basic/runtime/sound\"\n")
	}
	if g.window {
		out.WriteString("\t_ \"github.com/andrewloable/go-basic/runtime/window\"\n")
	}
	out.WriteString(")\n\n")

	// Emit suppress-unused helpers so the generated code always compiles even
	// when some imports are not yet exercised by TODO stubs.
	out.WriteString("// Suppress unused import warnings.\n")
	out.WriteString("var _ = fmt.Sprintf\n")
	if g.imports["os"] {
		out.WriteString("var _ = os.Exit\n")
	}
	out.WriteString("var _ = rt.Abs\n")
	out.WriteString("\n")

	// Emit package-level variable declarations for SHARED variables.
	if len(g.packageVars) > 0 {
		out.WriteString("// Package-level variables (SHARED across SUBs).\n")
		for _, pv := range g.packageVars {
			fmt.Fprintf(&out, "var %s %s\n", pv.name, pv.typ)
		}
		out.WriteString("\n")
	}
	for i := range g.lengths {
		fmt.Fprintf(&out, "var %s int // of a STRING * n\n", lengthName(i))
	}

	// Declare rng, errState, fm at package level so they are accessible
	// from SUB/FUNCTION/DEF FN bodies as well as basicMain().
	if g.needRng {
		out.WriteString("var rng = rt.NewRNG()\n")
	}
	if g.needErrState {
		out.WriteString("var errState = rt.NewErrorState()\n")
	}
	out.WriteString(g.handlerDecls())
	if g.needFileManager {
		out.WriteString("var fm = rt.NewFileManager()\n")
	}
	if g.needRng || g.needErrState || g.needFileManager {
		out.WriteString("\n")
	}

	// The DATA pool is also shared: READ and RESTORE may stand in a procedure.
	if hasData {
		g.emitDataPoolInit(&out)
		out.WriteString("var dataIdx int\n\n")
	}

	// main function — delegates to rt.RunMain so the main OS thread is
	// available for Ebitengine window creation (required by macOS).
	out.WriteString("func main() {\n")
	out.WriteString("\trt.RunMain(basicMain)\n")
	out.WriteString("}\n\n")

	out.WriteString("func basicMain() {\n")

	// Close all files at program exit.
	if g.needFileManager {
		out.WriteString("\tdefer fm.FileCloseAll()\n")
	}

	// Emit hoisted variable declarations (goto-over-declaration fix).
	if len(g.hoistedVars) > 0 {
		out.WriteString("\t// Hoisted variable declarations (avoids goto-over-declaration errors).\n")
		for _, hv := range g.hoistedVars {
			fmt.Fprintf(&out, "\tvar %s %s\n", hv.name, hv.typ)
		}
		// Suppress unused variable errors for hoisted variables.
		for _, hv := range g.hoistedVars {
			fmt.Fprintf(&out, "\t_ = %s\n", hv.name)
		}
		out.WriteString("\n")
	}

	out.WriteString(consts)
	out.WriteString(g.autoArrayCode(false))
	out.Write(g.bodyCode())
	out.WriteString("}\n")

	// Append SUB/FUNCTION declarations.
	if g.funcBuf.Len() > 0 {
		out.WriteString("\n")
		out.Write(g.funcBuf.Bytes())
	}

	return out.String(), nil
}

// ---------------------------------------------------------------------------
// Pre-pass: collect labels, line numbers, and DATA values
// ---------------------------------------------------------------------------

// collectLabelsAndData performs a pre-pass over the AST to:
//   - Record all label/line-number definitions (labelMap)
//   - Record all GOTO targets (referencedLabels; GOSUB uses closures) so we only emit
//     labels that are actually jumped to — Go considers unused labels a
//     compile error, so emitting unreferenced labels would break the output.
//   - Collect DATA values into the dataPool for READ statement access.
func (g *CodeGenerator) collectLabelsAndData(stmts []ast.Statement) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.LabelStatement:
			g.labelMap[strings.ToUpper(s.Name)] = true
			g.dataLabelMap[strings.ToUpper(s.Name)] = len(g.dataPool) // RESTORE finds the next DATA
		case *ast.LineNumberStatement:
			g.labelMap[fmt.Sprintf("%d", s.Number)] = true
			g.dataLabelMap[fmt.Sprintf("%d", s.Number)] = len(g.dataPool)
		case *ast.DataStatement:
			g.dataPool = append(g.dataPool, s.Values...)
		case *ast.ReadStatement:
			if !s.IsInput {
				g.hasRead = true
			}
		case *ast.RestoreStatement:
			g.hasRead = true

		// Collect GOTO targets — these become goto labels in Go.
		case *ast.GotoStatement:
			g.referencedLabels[strings.ToUpper(s.Target)] = true
		case *ast.OnErrorGotoStatement:
			if s.Target != "0" && s.Target != "" {
				key := strings.ToUpper(s.Target)
				g.referencedLabels[key] = true // keep: ensures the label is emitted
			}
		case *ast.ResumeStatement:
			if s.Type != "" && s.Type != "NEXT" {
				g.referencedLabels[strings.ToUpper(s.Type)] = true
			}
		case *ast.OnComputedGotoStatement:
			for _, t := range s.Targets {
				g.referencedLabels[strings.ToUpper(t)] = true
			}

		// Recurse into nested blocks.
		case *ast.IfStatement:
			g.collectLabelsAndData(s.ThenBlock)
			for _, clause := range s.ElseIfClauses {
				g.collectLabelsAndData(clause.Body)
			}
			g.collectLabelsAndData(s.ElseBlock)
		case *ast.ForStatement:
			g.collectLabelsAndData(s.Body)
		case *ast.WhileStatement:
			g.collectLabelsAndData(s.Body)
		case *ast.DoLoopStatement:
			g.collectLabelsAndData(s.Body)
		case *ast.SubDeclaration:
			g.collectLabelsAndData(s.Body)
		case *ast.FunctionDeclaration:
			g.collectLabelsAndData(s.Body)
		case *ast.SelectCaseStatement:
			for _, c := range s.Cases {
				g.collectLabelsAndData(c.Body)
			}
			g.collectLabelsAndData(s.ElseBlock)
		case *ast.DefFnDeclaration:
			g.collectLabelsAndData(s.Body)
		}
	}
}

// ---------------------------------------------------------------------------
// Pre-pass: collect variables for hoisting (goto-over-declaration fix)
// ---------------------------------------------------------------------------

// collectMainVariables walks the main-level statements (not SUB/FUNCTION) and
// records every variable that will need a `var` declaration. These
// declarations are hoisted to the top of basicMain() so that no goto can jump
// over a variable declaration — which is a compile error in Go.
func (g *CodeGenerator) collectMainVariables(stmts []ast.Statement) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.LetStatement:
			// Skip hoisting if the variable name matches a SUB/FUNCTION name.
			// Such LetStatements are actually CALL-style invocations parsed as
			// assignments; hoisting them as int16 vars would shadow the function.
			if g.subFuncNames[strings.ToUpper(s.Name.Name)] {
				// But still hoist the variables in the arguments of the call.
				if fc, ok := s.Value.(*ast.FunctionCall); ok {
					for _, arg := range fc.Args {
						g.collectExprVars(arg)
					}
				}
				break
			}
			name := mangleName(s.Name.Name + s.Name.TypeSuffix)
			goT := g.goTypeForIdent(s.Name.Name + s.Name.TypeSuffix)
			g.addHoistedVar(name, goT)
			// Also scan RHS expression for implicit variable references.
			g.collectExprVars(s.Value)

		case *ast.ForStatement:
			counter := mangleName(s.Counter.Name + s.Counter.TypeSuffix)
			goT := g.goTypeForIdent(s.Counter.Name + s.Counter.TypeSuffix)
			g.addHoistedVar(counter, goT)
			g.collectMainVariables(s.Body)

		case *ast.DimStatement:
			for _, d := range s.Declarations {
				g.addHoistedVar(g.declName(d), g.goTypeForDim(d))
			}
		case *ast.RedimStatement:
			for _, d := range s.Declarations {
				if len(d.Dimensions) > 0 {
					g.addHoistedVar(g.declName(d), g.goTypeForDim(d))
				}
			}
		case *ast.ScopeStatement:
			g.hoistScopeDecls(s, stmts)

		case *ast.ReadStatement:
			for _, v := range s.Variables {
				if ident, ok := v.(*ast.Identifier); ok {
					name := mangleName(ident.Name + ident.TypeSuffix)
					goT := g.goTypeForIdent(ident.Name + ident.TypeSuffix)
					g.addHoistedVar(name, goT)
				} else {
					g.collectExprVars(v) // variables in an array index
				}
			}

		case *ast.FileInputStatement:
			for _, v := range s.Variables {
				if ident, ok := v.(*ast.Identifier); ok {
					name := mangleName(ident.Name + ident.TypeSuffix)
					goT := g.goTypeForIdent(ident.Name + ident.TypeSuffix)
					g.addHoistedVar(name, goT)
				}
			}

		case *ast.MidAssignStatement:
			g.collectExprVars(s.Target)
			g.collectExprVars(s.Start)
			g.collectExprVars(s.Length)
			g.collectExprVars(s.Value)

		case *ast.DelayStatement:
			g.collectExprVars(s.Seconds)

		case *ast.FieldStatement:
			g.collectExprVars(s.FileNum)
			for _, f := range s.Fields {
				g.collectExprVars(f.Length)
				g.collectExprVars(targetOr(f.Target, f.VarName))
			}

		case *ast.LsetStatement:
			g.collectExprVars(targetOr(s.Target, s.Variable))
			g.collectExprVars(s.Value)
		case *ast.RsetStatement:
			g.collectExprVars(targetOr(s.Target, s.Variable))
			g.collectExprVars(s.Value)

		case *ast.GetStatement:
			g.collectExprVars(s.FileNum)
			g.collectExprVars(s.RecordOrPos)
			g.collectExprVars(s.Variable)
		case *ast.PutStatement:
			g.collectExprVars(s.FileNum)
			g.collectExprVars(s.RecordOrPos)
			g.collectExprVars(s.Variable)

		case *ast.IfStatement:
			g.collectExprVars(s.Condition)
			g.collectMainVariables(s.ThenBlock)
			for _, clause := range s.ElseIfClauses {
				g.collectMainVariables(clause.Body)
			}
			g.collectMainVariables(s.ElseBlock)
		case *ast.WhileStatement:
			g.collectMainVariables(s.Body)
		case *ast.DoLoopStatement:
			g.collectMainVariables(s.Body)
		case *ast.SelectCaseStatement:
			for _, c := range s.Cases {
				g.collectMainVariables(c.Body)
			}
			g.collectMainVariables(s.ElseBlock)
			// DefFnDeclaration: do NOT recurse — the body's "FNName = expr" assignment
			// is scoped to the generated Go function, not to main(). Recursing would
			// hoist "FNName" as a float variable and shadow the function.
		}
	}
}

// collectExprVars walks an expression tree and hoists any identifiers found.
// This handles the case where variables are used only in RHS expressions
// (never assigned to) — BASIC implicitly creates them with their zero value.
func (g *CodeGenerator) collectExprVars(expr ast.Expression) {
	if expr == nil {
		return
	}
	switch e := expr.(type) {
	case *ast.Identifier:
		upper := strings.ToUpper(e.Name + e.TypeSuffix)
		if g.subFuncNames[upper] {
			return
		}
		// Skip known builtins
		if isBuiltinIdent(upper) {
			return
		}
		name := mangleName(e.Name + e.TypeSuffix)
		goT := g.goTypeForIdent(e.Name + e.TypeSuffix)
		g.addHoistedVar(name, goT)
	case *ast.BinaryExpr:
		g.collectExprVars(e.Left)
		g.collectExprVars(e.Right)
	case *ast.UnaryExpr:
		g.collectExprVars(e.Operand)
	case *ast.GroupExpr:
		g.collectExprVars(e.Inner)
	case *ast.FunctionCall:
		for i, arg := range e.Args {
			if i > 0 || !isBoundsFunc(e.Name) { // LBOUND(A): an array
				g.collectExprVars(arg)
			}
		}
	case *ast.ArrayAccess:
		for _, idx := range e.Indices {
			g.collectExprVars(idx)
		}
	case *ast.FieldAccessExpression:
		g.collectExprVars(e.Object)
	}
}

// collectSharedVars walks all SUB/FUNCTION declarations and finds
// SHARED statements, marking those variables as package-level.
func (g *CodeGenerator) collectSharedVars(stmts []ast.Statement) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *ast.SubDeclaration:
			g.collectSharedFromBody(s.Body)
		case *ast.FunctionDeclaration:
			g.collectSharedFromBody(s.Body)
		}
	}
}

// collectSharedFromBody scans a SUB/FUNCTION body for SHARED scope statements
// and registers each listed variable as a package-level variable.
func (g *CodeGenerator) collectSharedFromBody(body []ast.Statement) {
	for _, stmt := range body {
		scope, ok := stmt.(*ast.ScopeStatement)
		if !ok || scope.Modifier != "SHARED" {
			continue
		}
		for i := range scope.Variables {
			g.addSharedVar(scope, i)
			g.mainOnly[g.scopeName(scope, i)] = true
		}
	}
}

// collectConstants walks top-level statements and promotes any CONST
// declarations and DIM SHARED variables to package-level variables so
// they are accessible from SUB/FUNCTION bodies.
func (g *CodeGenerator) collectConstants(stmts []ast.Statement) {
	for _, stmt := range stmts {
		walkStatement(stmt, func(s ast.Statement) { // also in a block
			if c, ok := s.(*ast.ConstStatement); ok {
				name := mangleName(c.Name)
				g.constNames[name] = true
				g.addPackageVar(name, g.constType(c))
			}
		})
		switch s := stmt.(type) {
		case *ast.ScopeStatement:
			if s.IsShared {
				for i := range s.Variables {
					g.addSharedVar(s, i)
				}
			}
		case *ast.DimStatement:
			if s.IsShared {
				for _, d := range s.Declarations {
					g.addPackageVar(g.declName(d), g.goTypeForDim(d))
				}
			}
		case *ast.RedimStatement:
			if s.IsShared {
				for _, d := range s.Declarations {
					g.addPackageVar(g.declName(d), g.goTypeForDim(d))
				}
			}
		}
	}
}

// addPackageVar records a variable for package-level emission, avoiding duplicates.
func (g *CodeGenerator) addPackageVar(name, goType string) {
	delete(g.mainOnly, name)
	if !g.packageVarSet[name] {
		g.packageVarSet[name] = true
		g.packageVars = append(g.packageVars, hoistedVar{name: name, typ: goType})
		g.sharedVars[name] = true
	}
}

// addHoistedVar records a variable for hoisting, avoiding duplicates.
// Variables that are already package-level (SHARED) are skipped.
func (g *CodeGenerator) addHoistedVar(name, goType string) {
	if g.sharedVars[name] && !g.hidden(name) {
		return // already declared at package level
	}
	if !g.hoistedSet[name] {
		g.hoistedSet[name] = true
		g.hoistedVars = append(g.hoistedVars, hoistedVar{name: name, typ: goType})
		// Record type on first registration only — DIM (with explicit AS type)
		// appears before LET in source order and its type should win over the
		// suffix-based inference used for bare variable names.
		g.hoistedTypes[name] = goType
	}
}

// ---------------------------------------------------------------------------
// Indentation helpers
// ---------------------------------------------------------------------------

func (g *CodeGenerator) writeIndent() {
	for i := 0; i < g.indent; i++ {
		g.buf.WriteByte('\t')
	}
}

func (g *CodeGenerator) writeLine(s string) {
	g.writeIndent()
	g.buf.WriteString(s)
	g.buf.WriteByte('\n')
}

func (g *CodeGenerator) writeLinef(format string, args ...any) {
	g.writeIndent()
	fmt.Fprintf(&g.buf, format, args...)
	g.buf.WriteByte('\n')
}

// funcWriteIndent writes indentation into funcBuf.
func (g *CodeGenerator) funcWriteIndent(indent int) {
	for range indent {
		g.funcBuf.WriteByte('\t')
	}
}

func (g *CodeGenerator) funcWriteLine(indent int, s string) {
	g.funcWriteIndent(indent)
	g.funcBuf.WriteString(s)
	g.funcBuf.WriteByte('\n')
}

func (g *CodeGenerator) funcWriteLinef(indent int, format string, args ...any) {
	g.funcWriteIndent(indent)
	fmt.Fprintf(&g.funcBuf, format, args...)
	g.funcBuf.WriteByte('\n')
}

// ---------------------------------------------------------------------------
// DATA pool initializer
// ---------------------------------------------------------------------------

func (g *CodeGenerator) emitDataPoolInit(out *bytes.Buffer) {
	out.WriteString("var dataPool = []interface{}{\n")
	for _, expr := range g.dataPool {
		out.WriteString("\t")
		switch e := expr.(type) {
		case *ast.NumberLiteral:
			code := formatGoNumber(e)
			var item any = e.Value
			if n, err := strconv.ParseInt(code, 10, 64); err == nil {
				item = n
			}
			if e.DataText != "" && e.DataText != fmt.Sprint(item) {
				code = fmt.Sprintf("rt.DataItem{Text: %q, Value: %s}", e.DataText, code)
			}
			out.WriteString(code)
		case *ast.StringLiteral:
			code := strconv.Quote(e.Value)
			if t := strings.TrimSpace(e.Value); e.Quoted && (t == "" || strings.ContainsRune("0123456789+-.&", rune(t[0]))) {
				code = "rt.QuotedItem(" + code + ")" // else DataNumber sees that it is no number
			}
			out.WriteString(code)
		default:
			out.WriteString("nil")
		}
		out.WriteString(",\n")
	}
	out.WriteString("}\n")
}
