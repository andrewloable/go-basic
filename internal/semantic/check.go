package semantic

import (
	"fmt"
	"slices"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
)

// ---------------------------------------------------------------------------
// Checks of types, subscripts and names
//
// The Resolver finds the names. The checker runs after it and reports what is
// certainly wrong in every BASIC: a string where a number is needed, a wrong
// number of subscripts, a new value for a constant, and names that clash. For
// an expression it knows only whether it is a string, a number or a record.
// Whenever that is not certain it is unknown, and the checker says nothing: a
// false error on a valid program is worse than a missing one.
//
// It does not use the symbol table for variables, because there the scalar A and
// the array A() have one entry. It has its own scopes in two passes: collect
// reads the declarations of the whole program, and statements checks it. The
// parser has already dropped the suffix of names with their default type, so
// that equal names are the same variable.
//
// Expressions are in check_expressions.go, arrays in check_arrays.go, and
// constants and TYPE blocks in check_declarations.go.
// ---------------------------------------------------------------------------

type kind int

const (
	unknownKind kind = iota
	numberKind
	stringKind
	recordKind
)

// valueType is what the checker knows about a value or variable.
type valueType struct {
	kind   kind
	record string // upper-cased name of the TYPE of a record
	single bool   // a SINGLE variable
}

func (t valueType) String() string {
	switch t.kind {
	case numberKind:
		return "a number"
	case stringKind:
		return "a string"
	case recordKind:
		return "a record of TYPE " + t.record
	}
	return "unknown"
}

// conflict reports whether a and b certainly do not fit together.
func conflict(a, b valueType) bool {
	return a.kind != unknownKind && b.kind != unknownKind && (a.kind != b.kind || a.record != b.record)
}

// checkScope holds the declarations of the main program or of one procedure.
// The keys are upper-cased names with the suffix that the parser left.
type checkScope struct {
	main    *checkScope // nil in the main program
	isDefFn bool        // sees all variables of the main program
	scalars map[string]valueType
	params  map[string]bool
	arrays  map[string]*arrayInfo
	consts  map[string]*ast.ConstStatement

	// In the main program: names that every SUB and FUNCTION sees.
	sharedScalars, sharedArrays map[string]bool

	// SHARED A without parentheses: the scalar, or the array if there is no scalar.
	bareShared map[string]bool

	resultName string // FUNCTION or DEF FN: its name
	resultType valueType
}

func newCheckScope(main *checkScope) *checkScope {
	return &checkScope{
		main:          main,
		scalars:       make(map[string]valueType),
		params:        make(map[string]bool),
		arrays:        make(map[string]*arrayInfo),
		consts:        make(map[string]*ast.ConstStatement),
		sharedScalars: make(map[string]bool),
		sharedArrays:  make(map[string]bool),
		bareShared:    make(map[string]bool),
	}
}

// procedure is a SUB, FUNCTION or DEF FN with a body.
type procedure struct {
	name   string // upper-cased, as declared
	isSub  bool
	params []ast.Parameter
	arrays []*arrayInfo // for each of params: nil for a scalar
	result valueType
	scope  *checkScope
	body   []ast.Statement
}

type checkError struct {
	pos ast.Position
	msg string
}

// scopedName is a name in the program, or for a word that QuickBASIC does not reserve
// (see isExtension) in one scope.
type scopedName struct {
	scope *checkScope
	name  string
}

func scoped(s *checkScope, name string) scopedName {
	if isExtension(name) {
		return scopedName{s, name}
	}
	return scopedName{nil, name}
}

type checker struct {
	table  *SymbolTable
	types  map[string]*ast.TypeBlockStatement
	procs  map[ast.Statement]*procedure
	byName map[string]*procedure
	main   *checkScope
	errs   []checkError

	constValues map[*ast.ConstStatement]*constResult // see namedConst

	passings []passing
	bounds   []boundsUse
	before   *ast.ConstStatement // variableIn accepts only the constants before it

	assigned map[scopedName]ast.Position // the scalars that get a value, and where
	called   map[scopedName]bool         // the built-in functions with arguments
	bare     []*ast.Identifier           // functions such as INT without arguments
}

// check returns the errors in the program, in the order of the source. known are
// the errors of the Resolver: a second error for the same place is left out.
func check(prog *ast.Program, table *SymbolTable, known []string) []string {
	c := &checker{
		table:  table,
		types:  make(map[string]*ast.TypeBlockStatement),
		procs:  make(map[ast.Statement]*procedure),
		byName: make(map[string]*procedure),
		main:   newCheckScope(nil),

		constValues: make(map[*ast.ConstStatement]*constResult),
		assigned:    make(map[scopedName]ast.Position),
		called:      make(map[scopedName]bool),
	}
	c.collectProgram(prog.Statements)
	for _, stmt := range prog.Statements {
		if p := c.procs[stmt]; p != nil {
			c.procedure(stmt, p)
		} else {
			c.statement(c.main, stmt)
		}
	}
	c.duplicateConsts(prog.Statements)
	c.checkDims()
	for _, id := range c.bare {
		if name := strings.ToUpper(id.Name + id.TypeSuffix); c.assigned[scopedName{nil, name}].Line == 0 {
			c.countBuiltin(&ast.FunctionCall{BasePos: id.BasePos}, name)
		}
	}
	for key, pos := range c.assigned {
		if c.called[key] && builtinArgs[key.name] != "" {
			c.errorf(pos, "%s is a function and cannot be a variable", key.name)
		}
	}

	slices.SortStableFunc(c.errs, func(a, b checkError) int {
		if a.pos.Line != b.pos.Line {
			return a.pos.Line - b.pos.Line
		}
		return a.pos.Column - b.pos.Column
	})
	var out []string
	last := ""
	for _, e := range c.errs {
		place := fmt.Sprintf("%d:%d: ", e.pos.Line, e.pos.Column)
		if place == last || slices.ContainsFunc(known, func(s string) bool { return strings.HasPrefix(s, place) }) {
			continue
		}
		last = place
		out = append(out, place+e.msg)
	}
	return out
}

func (c *checker) errorf(pos ast.Position, format string, args ...any) {
	c.errs = append(c.errs, checkError{pos, fmt.Sprintf(format, args...)})
}

func (c *checker) mismatch(pos ast.Position, format string, args ...any) {
	c.errorf(pos, "type mismatch: "+format, args...)
}

// ---------------------------------------------------------------------------
// Pass 1: declarations
// ---------------------------------------------------------------------------

// blocksOf returns the statement lists in a block statement. Procedures are not
// blocks.
func blocksOf(stmt ast.Statement) [][]ast.Statement {
	switch s := stmt.(type) {
	case *ast.IfStatement:
		blocks := [][]ast.Statement{s.ThenBlock}
		for _, clause := range s.ElseIfClauses {
			blocks = append(blocks, clause.Body)
		}
		return append(blocks, s.ElseBlock)
	case *ast.ForStatement:
		return [][]ast.Statement{s.Body}
	case *ast.WhileStatement:
		return [][]ast.Statement{s.Body}
	case *ast.DoLoopStatement:
		return [][]ast.Statement{s.Body}
	case *ast.SelectCaseStatement:
		var blocks [][]ast.Statement
		for _, clause := range s.Cases {
			blocks = append(blocks, clause.Body)
		}
		return append(blocks, s.ElseBlock)
	}
	return nil
}

// eachStatement calls visit for all statements in stmts and in nested blocks.
func eachStatement(stmts []ast.Statement, visit func(ast.Statement)) {
	for _, stmt := range stmts {
		visit(stmt)
		for _, block := range blocksOf(stmt) {
			eachStatement(block, visit)
		}
	}
}

func (c *checker) collectProgram(stmts []ast.Statement) {
	collectTypes := func(stmt ast.Statement) {
		if s, ok := stmt.(*ast.TypeBlockStatement); ok && c.types[strings.ToUpper(s.Name)] == nil {
			c.types[strings.ToUpper(s.Name)] = s
		}
	}
	eachStatement(stmts, collectTypes)
	for _, stmt := range stmts {
		if p := c.newProcedure(stmt); p != nil {
			c.procs[stmt] = p
			if first := c.byName[p.name]; first == nil {
				c.byName[p.name] = p
			} else {
				c.duplicateProc(stmt.Pos(), p.name, first)
			}
			eachStatement(p.body, collectTypes)
		}
	}
	c.collect(c.main, stmts)
	for _, stmt := range stmts {
		if p := c.procs[stmt]; p != nil {
			c.collectParams(p)
			c.collect(p.scope, p.body)
		}
	}
}

// newProcedure returns the procedure that stmt declares, or nil.
func (c *checker) newProcedure(stmt ast.Statement) *procedure {
	p := &procedure{scope: newCheckScope(c.main)}
	switch s := stmt.(type) {
	case *ast.SubDeclaration:
		if s.IsForward {
			return nil
		}
		p.name, p.isSub, p.params, p.body = strings.ToUpper(s.Name), true, s.Params, s.Body
		return p
	case *ast.FunctionDeclaration:
		if s.IsForward {
			return nil
		}
		p.name, p.params, p.body = strings.ToUpper(s.Name), s.Params, s.Body
		p.result = c.typeNamed(s.ReturnType, s.Name)
	case *ast.DefFnDeclaration:
		p.name, p.params, p.body = strings.ToUpper(s.Name), s.Params, s.Body
		p.result = c.typeNamed("", s.Name)
		p.scope.isDefFn = true
	default:
		return nil
	}
	p.scope.resultName, p.scope.resultType = p.name, p.result
	return p
}

func (c *checker) collectParams(p *procedure) {
	p.arrays = make([]*arrayInfo, len(p.params))
	for i, param := range p.params {
		name, t := strings.ToUpper(param.Name), c.typeNamed(param.Type, param.Name)
		if p.scope.params[name] && !param.IsArray || p.scope.arrays[name] != nil && param.IsArray {
			c.duplicate(param.BasePos, param.Name, "twice a parameter of "+p.name)
		}
		if param.IsArray {
			p.arrays[i] = &arrayInfo{name: param.Name, elem: t, isParam: true}
			p.scope.arrays[name] = p.arrays[i]
		} else {
			p.scope.scalars[name] = t
			p.scope.params[name] = true
		}
	}
}

// typeNamed returns the type in an AS clause, or the default type of name when
// there is none.
func (c *checker) typeNamed(asType, name string) valueType {
	switch asType = strings.ToUpper(asType); asType {
	case "INTEGER", "LONG", "DOUBLE", "%", "&", "#":
		return valueType{kind: numberKind}
	case "SINGLE", "!":
		return valueType{kind: numberKind, single: true}
	case "STRING", "$":
		return valueType{kind: stringKind}
	case "":
		switch c.table.ResolveType(name) {
		case TypeString:
			return valueType{kind: stringKind}
		case TypeSingle:
			return valueType{kind: numberKind, single: true}
		}
		return valueType{kind: numberKind}
	}
	if c.types[asType] != nil {
		return valueType{kind: recordKind, record: asType}
	}
	return valueType{}
}

func (c *checker) collect(s *checkScope, stmts []ast.Statement) {
	eachStatement(stmts, func(stmt ast.Statement) {
		switch st := stmt.(type) {
		case *ast.ConstStatement:
			if name := strings.ToUpper(st.Name); s.consts[name] == nil {
				s.consts[name] = st
			}
		case *ast.DimStatement:
			for _, d := range st.Declarations {
				c.declare(s, d, st.IsShared, false)
			}
		case *ast.RedimStatement:
			for _, d := range st.Declarations {
				c.declare(s, d, st.IsShared, true)
			}
		case *ast.ScopeStatement:
			c.collectScopeStatement(s, st)
		}
	})
}

// declare records the declaration of a variable in DIM, REDIM or STATIC.
func (c *checker) declare(s *checkScope, d ast.DimDecl, shared, redim bool) {
	name := strings.ToUpper(d.Name + d.TypeSuffix)
	if len(d.Dimensions) > 0 {
		c.declareArray(s, d, redim)
		if shared {
			s.sharedArrays[name] = true
		}
		return
	}
	c.declareScalar(s, name, c.typeNamed(d.ElementType, name))
	if shared {
		s.sharedScalars[name] = true
	}
}

func (c *checker) declareScalar(s *checkScope, name string, t valueType) {
	if old, ok := s.scalars[name]; ok && old != t { // DIM in two branches
		t = valueType{}
	}
	s.scalars[name] = t
}

func (c *checker) collectScopeStatement(s *checkScope, st *ast.ScopeStatement) {
	for i, v := range st.Variables {
		if v == "" || i >= len(st.Decls) || i >= len(st.IsArray) {
			continue // SUB name STATIC
		}
		d, name := st.Decls[i], strings.ToUpper(v)
		t := c.typeNamed(d.ElementType, name)
		if st.Modifier == "SHARED" && s.main != nil {
			switch {
			case st.IsArray[i]:
				a := s.main.arrays[name]
				if a == nil {
					a = &arrayInfo{name: v, elem: t}
					s.main.arrays[name] = a
				}
				s.arrays[name] = a
			default:
				s.bareShared[name] = true
				if old, ok := s.main.scalars[name]; ok {
					t = old
				} else if d.ElementType != "" {
					s.main.scalars[name] = t
				}
				s.scalars[name] = t
			}
			continue
		}
		shared := st.IsShared || st.Modifier == "SHARED"
		switch {
		case len(d.Dimensions) > 0:
			c.declare(s, d, shared, false)
		case st.IsArray[i]:
			if s.arrays[name] == nil {
				s.arrays[name] = &arrayInfo{name: v, elem: t, typed: d.ElementType != ""}
			}
			s.sharedArrays[name] = s.sharedArrays[name] || shared
		default:
			c.declareScalar(s, name, t)
			s.sharedScalars[name] = s.sharedScalars[name] || shared
		}
	}
}

// ---------------------------------------------------------------------------
// Names
// ---------------------------------------------------------------------------

// constant returns the constant with this name in the scope s, or nil. A
// declaration in a procedure hides a constant of the main program.
func (s *checkScope) constant(name string) *ast.ConstStatement {
	if k := s.consts[name]; k != nil || s.main == nil {
		return k
	}
	if _, hidden := s.scalars[name]; hidden {
		return nil
	}
	return s.main.consts[name]
}

// scalar returns the type of the scalar variable with this name in s.
func (c *checker) scalar(s *checkScope, name string) valueType {
	if t, ok := s.scalars[name]; ok {
		return t
	}
	if s.main != nil && (s.isDefFn || s.main.sharedScalars[name]) {
		if t, ok := s.main.scalars[name]; ok {
			return t
		}
	}
	return c.typeNamed("", name)
}

// function returns the FUNCTION or DEF FN that name means, or nil. The suffix may
// be missing in the call or in the declaration, if the type is the same.
func (c *checker) function(name string) *procedure {
	if p := c.byName[name]; p != nil {
		if p.isSub {
			return nil
		}
		return p
	}
	base := baseName(name)
	if base != name {
		p := c.byName[base]
		if p != nil && !p.isSub && !conflict(p.result, c.typeNamed("", name)) {
			return p
		}
		return nil
	}
	for _, suffix := range "%&!#$" {
		if p := c.byName[name+string(suffix)]; p != nil && !p.isSub {
			return p
		}
	}
	return nil
}

// baseName returns name without its type suffix.
func baseName(name string) string { return strings.TrimRight(name, "%&!#$") }

// isResult reports whether the scalar name is the result variable of the
// FUNCTION or DEF FN s. In a numeric FUNCTION F, F$ is another variable.
func (c *checker) isResult(s *checkScope, name string) bool {
	switch {
	case s.resultName == "" || baseName(name) != baseName(s.resultName):
		return false
	case name == s.resultName:
		return true
	case s.params[name]:
		return false
	case name == baseName(name):
		return true
	}
	return s.resultName == baseName(s.resultName) && !conflict(s.resultType, c.typeNamed("", name))
}

// procedureNamed returns the procedure whose name cannot be used for the scalar
// name, or nil. S$ is not the name of SUB S or FUNCTION S.
func (c *checker) procedureNamed(name string) *procedure {
	if p := c.byName[name]; p != nil {
		return p
	}
	if name == baseName(name) {
		return c.function(name)
	}
	return nil
}

func (c *checker) duplicate(pos ast.Position, name, what string) {
	c.errorf(pos, "duplicate definition: %s is %s", name, what)
}

// duplicateProc reports name as the name of the procedure p.
func (c *checker) duplicateProc(pos ast.Position, name string, p *procedure) {
	if p.isSub {
		c.duplicate(pos, name, "a SUB")
	} else if p.scope.isDefFn {
		c.duplicate(pos, name, "a DEF FN")
	} else {
		c.duplicate(pos, name, "a FUNCTION")
	}
}
