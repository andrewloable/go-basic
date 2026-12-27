package parser

import (
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
	"github.com/loabletech/go-basic/internal/lexer"
)

// ---------------------------------------------------------------------------
// Names with the default type suffix
//
// A name without a suffix is the name with the suffix of its default type: A
// and A! are one variable, and after DEFINT A-Z so are A and A%. The parser
// therefore drops a suffix that is equal to the default type, so that every
// later phase sees one name. DEFINT and the like hold for the whole program,
// so they are read before parsing.
//
// The suffix stays where the name without it is something else:
//   - in a scope with DIM A AS INTEGER, A! is another variable than A, while A%
//     is the same variable, so there the suffix % is dropped;
//   - A! is another name than FUNCTION A%, SUB A or the keyword A.
//
// The suffix is no part of the name of a constant, so it is always dropped: after
// CONST N% = 5 the names N, N% and N& all mean this constant.
// ---------------------------------------------------------------------------

const typeSuffixes = "%&!#$"

// otherType stands for the type of a record in typedNames.
const otherType = '?'

// suffixOf maps the type in an AS clause to its suffix.
var suffixOf = map[string]byte{"INTEGER": '%', "LONG": '&', "SINGLE": '!', "DOUBLE": '#', "STRING": '$'}

// declKey is an upper-cased name without suffix. An array and a scalar of the
// same name are different variables.
type declKey struct {
	name  string
	array bool
}

// typedNames holds the declarations of one scope: the suffix of the type in the
// AS clause of a name without a suffix, otherType for a record, or 0 if the name
// has its default type.
type typedNames struct {
	decls    map[declKey]byte
	shared   []sharedName    // SHARED A: declared in the main program
	seesMain bool            // DEF FN
	consts   map[string]bool // CONST
	scalars  map[string]bool // declared scalars, which hide a constant
}

// sharedName is a name of SHARED without AS, and its suffix or 0.
type sharedName struct {
	declKey
	suffix byte
}

func newTypedNames() *typedNames {
	return &typedNames{decls: map[declKey]byte{}, consts: map[string]bool{}, scalars: map[string]bool{}}
}

// nameScan finds the suffixes to drop.
type nameScan struct {
	tokens     []lexer.Token
	defaults   [26]byte // default suffix for each first letter
	main       *typedNames
	mainShared map[declKey]byte // DIM SHARED: also seen by SUB and FUNCTION
	scopes     []*typedNames    // the scope of each token
	otherName  map[string]bool  // SUBs, and FUNCTIONs with another type

	arrayParams map[string][]bool // for each procedure: which parameters are arrays
	bareArrays  map[int]bool      // tokens that name an array without parentheses
}

// scanDefaultSuffixes returns the positions of the names whose suffix is equal
// to the default type. l is a copy of the lexer.
func scanDefaultSuffixes(l lexer.Lexer) map[ast.Position]bool {
	s := &nameScan{
		tokens:      l.AllTokens(),
		main:        newTypedNames(),
		mainShared:  map[declKey]byte{},
		otherName:   map[string]bool{},
		arrayParams: map[string][]bool{},
		bareArrays:  map[int]bool{},
	}
	s.scanDefTypes()
	s.scanScopes()
	s.scanBareArrays()
	drop := make(map[ast.Position]bool)
	for i, tok := range s.tokens {
		if s.scopes[i] != nil && tok.Type == lexer.TOKEN_IDENTIFIER && s.isDefault(i) {
			drop[ast.Position{Line: tok.Line, Column: tok.Column}] = true
		}
	}
	return drop
}

// typeOf returns the type of token i, or EOL outside the program.
func (s *nameScan) typeOf(i int) lexer.TokenType {
	if i < 0 || i >= len(s.tokens) {
		return lexer.TOKEN_EOL
	}
	return s.tokens[i].Type
}

// split returns the upper-cased name at token i, as the later phases know it,
// and its suffix or 0. FN A is the name FNA.
func (s *nameScan) split(i int) (base string, suffix byte) {
	lit := strings.ToUpper(s.tokens[i].Literal)
	if n := len(lit); n > 1 && strings.IndexByte(typeSuffixes, lit[n-1]) >= 0 {
		lit, suffix = lit[:n-1], lit[n-1]
	}
	if s.typeOf(i-1) == lexer.TOKEN_FN {
		lit = "FN" + lit
	}
	return lit, suffix
}

func (s *nameScan) defaultOf(base string) byte {
	if base != "" && base[0] >= 'A' && base[0] <= 'Z' && s.defaults[base[0]-'A'] != 0 {
		return s.defaults[base[0]-'A']
	}
	return '!'
}

// scanDefTypes reads DEFINT, DEFLNG, DEFSNG, DEFDBL and DEFSTR. The last one
// for a letter counts, as in the symbol table.
func (s *nameScan) scanDefTypes() {
	types := map[lexer.TokenType]byte{lexer.TOKEN_DEFINT: '%', lexer.TOKEN_DEFLNG: '&',
		lexer.TOKEN_DEFSNG: '!', lexer.TOKEN_DEFDBL: '#', lexer.TOKEN_DEFSTR: '$'}
	letter := func(i int) byte {
		if i < len(s.tokens) && s.tokens[i].Literal != "" {
			if c := strings.ToUpper(s.tokens[i].Literal[:1])[0]; c >= 'A' && c <= 'Z' {
				return c
			}
		}
		return 0
	}
	for i := range s.tokens {
		suffix := types[s.typeOf(i)]
		if suffix == 0 {
			continue
		}
		for j := i + 1; !isStatementEnd(s.typeOf(j)); j++ {
			first := letter(j)
			last := first
			if s.typeOf(j+1) == lexer.TOKEN_MINUS {
				last = letter(j + 2)
				j += 2
			}
			for c := min(first, last); c != 0 && c <= max(first, last); c++ {
				s.defaults[c-'A'] = suffix
			}
			if s.typeOf(j+1) == lexer.TOKEN_COMMA {
				j++
			}
		}
	}
}

// startsStatement reports whether token i is the first of a statement.
func (s *nameScan) startsStatement(i int) bool {
	switch s.typeOf(i - 1) {
	case lexer.TOKEN_EOL, lexer.TOKEN_COLON, lexer.TOKEN_LABEL, lexer.TOKEN_THEN, lexer.TOKEN_ELSE:
		return true
	case lexer.TOKEN_INTEGER: // a line number
		return s.typeOf(i-2) == lexer.TOKEN_EOL
	}
	return false
}

// scanScopes fills scopes, and the declarations in them. A token of a TYPE
// block has no scope: its names are fields.
func (s *nameScan) scanScopes() {
	s.scopes = make([]*typedNames, len(s.tokens))
	scope, inType, oneLine := s.main, false, false
	for i := range s.tokens {
		prev := s.typeOf(i - 1)
		switch t := s.typeOf(i); t {
		case lexer.TOKEN_TYPE:
			if s.startsStatement(i) {
				inType = true
			} else if prev == lexer.TOKEN_END {
				inType = false
			}
		case lexer.TOKEN_SUB, lexer.TOKEN_FUNCTION, lexer.TOKEN_DEF:
			switch {
			case prev == lexer.TOKEN_END:
				scope = s.main
			case prev == lexer.TOKEN_DECLARE:
				s.scanProc(i, newTypedNames())
			case s.startsStatement(i):
				proc := newTypedNames()
				proc.seesMain = t == lexer.TOKEN_DEF
				if end := s.scanProc(i, proc); end > 0 {
					scope = proc
					oneLine = t == lexer.TOKEN_DEF && s.typeOf(end) == lexer.TOKEN_EQ
				}
			}
		case lexer.TOKEN_DIM, lexer.TOKEN_REDIM, lexer.TOKEN_SHARED, lexer.TOKEN_STATIC,
			lexer.TOKEN_LOCAL, lexer.TOKEN_COMMON:
			if s.startsStatement(i) {
				s.scanDecls(i, scope)
			}
		case lexer.TOKEN_CONST:
			if s.startsStatement(i) {
				s.scanConsts(i, scope)
			}
		}
		if oneLine && isStatementEnd(s.typeOf(i)) {
			scope, oneLine = s.main, false
		}
		if !inType {
			s.scopes[i] = scope
		}
	}
}

// scanConsts reads the names of CONST A = 1, B = 2 at token i.
func (s *nameScan) scanConsts(i int, scope *typedNames) {
	for depth := 0; !isStatementEnd(s.typeOf(i)); i++ {
		switch s.typeOf(i) {
		case lexer.TOKEN_LPAREN:
			depth++
		case lexer.TOKEN_RPAREN:
			depth--
		case lexer.TOKEN_CONST, lexer.TOKEN_COMMA:
			if depth == 0 && s.typeOf(i+1) == lexer.TOKEN_IDENTIFIER {
				name, _ := s.split(i + 1)
				scope.consts[name] = true
			}
		}
	}
}

// scanBareArrays fills bareArrays: the names in ERASE, LBOUND, UBOUND and the
// graphics statements GET and PUT, the arguments for array parameters, and the
// names in SHARED that only an array of the main program has.
func (s *nameScan) scanBareArrays() {
	for i := range s.tokens {
		switch t := s.typeOf(i); t {
		case lexer.TOKEN_ERASE:
			for j := i + 1; !isStatementEnd(s.typeOf(j)); j++ {
				s.bareArrays[j] = true
			}
		case lexer.TOKEN_LBOUND, lexer.TOKEN_UBOUND:
			s.bareArrays[i+2] = true
		case lexer.TOKEN_GET, lexer.TOKEN_PUT:
			if next := s.typeOf(i + 1); s.startsStatement(i) && (next == lexer.TOKEN_LPAREN || next == lexer.TOKEN_STEP) {
				s.markArgs(i+1, []bool{false, true})
			}
		case lexer.TOKEN_SHARED:
			scope := s.scopes[i]
			if !s.startsStatement(i) || scope == nil || scope == s.main {
				continue
			}
			for j := i + 1; !isStatementEnd(s.typeOf(j)); j++ {
				if s.typeOf(j) == lexer.TOKEN_IDENTIFIER {
					name, _ := s.split(j)
					_, scalar := s.main.decls[declKey{name, false}]
					s.bareArrays[j] = !scalar && s.main.decls[declKey{name, true}] != 0
				}
			}
		case lexer.TOKEN_IDENTIFIER:
			name, _ := s.split(i)
			arrays := s.arrayParams[name]
			if len(arrays) == 0 {
				continue
			}
			if s.typeOf(i+1) == lexer.TOKEN_LPAREN {
				s.markArgs(i+2, arrays)
			} else if s.startsStatement(i) || s.typeOf(i-1) == lexer.TOKEN_CALL {
				s.markArgs(i+1, arrays)
			}
		}
	}
}

// markArgs adds the arguments from token i on that are only a name, and for
// which arrays is true, to bareArrays.
func (s *nameScan) markArgs(i int, arrays []bool) {
	first := true // token of the argument
	for arg, depth := 0, 0; arg < len(arrays) && depth >= 0 && !isStatementEnd(s.typeOf(i)); i++ {
		switch t := s.typeOf(i); {
		case t == lexer.TOKEN_LPAREN:
			depth++
		case t == lexer.TOKEN_RPAREN:
			depth--
		case t == lexer.TOKEN_COMMA && depth == 0:
			arg++
			first = true
			continue
		case first && arrays[arg]:
			next := s.typeOf(i + 1)
			s.bareArrays[i] = next == lexer.TOKEN_COMMA || next == lexer.TOKEN_RPAREN || isStatementEnd(next)
		}
		first = false
	}
}

// scanProc reads the head of the SUB, FUNCTION or DEF FN at token i. It returns
// the index after the parameters, or 0 for DEF SEG.
func (s *nameScan) scanProc(i int, proc *typedNames) int {
	isSub, isDef := s.typeOf(i) == lexer.TOKEN_SUB, s.typeOf(i) == lexer.TOKEN_DEF
	i++
	if s.typeOf(i) == lexer.TOKEN_FN {
		i++
	}
	if i >= len(s.tokens) {
		return 0
	}
	name, suffix := s.split(i)
	if isDef && !strings.HasPrefix(name, "FN") {
		return 0
	}
	i++
	if s.typeOf(i) == lexer.TOKEN_LPAREN {
		var arrays []bool
		i = s.scanList(i+1, true, func(key declKey, suffix, typed byte, _ bool) {
			arrays = append(arrays, key.array)
			if suffix == 0 {
				proc.decls[key] = typed
			}
			if !key.array {
				proc.scalars[key.name] = true
			}
		}) + 1
		s.arrayParams[name] = arrays
	}
	if !isSub && !isDef && s.typeOf(i) == lexer.TOKEN_AS && i+1 < len(s.tokens) {
		suffix = suffixOf[strings.ToUpper(s.tokens[i+1].Literal)]
	}
	if isSub || suffix != 0 && suffix != s.defaultOf(name) {
		s.otherName[name] = true
	}
	return i
}

// scanDecls reads the DIM, REDIM, SHARED, STATIC, LOCAL or COMMON at token i.
func (s *nameScan) scanDecls(i int, scope *typedNames) {
	fromMain := s.typeOf(i) == lexer.TOKEN_SHARED && scope != s.main
	shared := false
	for i++; ; i++ {
		t := s.typeOf(i)
		if t == lexer.TOKEN_SHARED {
			shared = true
		} else if t != lexer.TOKEN_LOCAL && t != lexer.TOKEN_STATIC && t != lexer.TOKEN_COMMON {
			break
		}
	}
	s.scanList(i, false, func(key declKey, suffix, typed byte, hasType bool) {
		if !fromMain && !key.array {
			scope.scalars[key.name] = true
		}
		switch {
		case fromMain && !hasType:
			scope.shared = append(scope.shared, sharedName{key, suffix})
			return
		case suffix != 0:
			return
		case fromMain: // SHARED A AS INTEGER is the A of the main program
			s.main.decls[key] = typed
		}
		if typed != 0 || scope.decls[key] == 0 {
			scope.decls[key] = typed
		}
		if shared && typed != 0 {
			s.mainShared[key] = typed
		}
	})
}

// scanList calls add for each name of a list of declarations that starts at
// token i, and returns the index of the token that ends it. hasType is true for
// a name with AS, and typed is the value for typedNames.
func (s *nameScan) scanList(i int, params bool, add func(key declKey, suffix, typed byte, hasType bool)) int {
	for {
		for s.typeOf(i) == lexer.TOKEN_BYVAL {
			i++
		}
		if isStatementEnd(s.typeOf(i)) || s.typeOf(i) == lexer.TOKEN_RPAREN {
			return i
		}
		name, suffix := s.split(i)
		key := declKey{name: name}
		i++
		if s.typeOf(i) == lexer.TOKEN_LPAREN {
			key.array = true
			for depth := 0; !isStatementEnd(s.typeOf(i)); i++ {
				if s.typeOf(i) == lexer.TOKEN_LPAREN {
					depth++
				} else if s.typeOf(i) == lexer.TOKEN_RPAREN {
					depth--
				}
				if depth == 0 {
					i++
					break
				}
			}
		}
		typed, hasType := byte(0), s.typeOf(i) == lexer.TOKEN_AS && i+1 < len(s.tokens)
		if hasType {
			typed = suffixOf[strings.ToUpper(s.tokens[i+1].Literal)]
			if typed == 0 {
				typed = otherType
			} else if typed == s.defaultOf(name) {
				typed = 0
			}
		}
		add(key, suffix, typed, hasType)
		for s.typeOf(i) != lexer.TOKEN_COMMA { // also skips STRING * n
			if isStatementEnd(s.typeOf(i)) || params && s.typeOf(i) == lexer.TOKEN_RPAREN {
				return i
			}
			i++
		}
		i++
	}
}

// isDefault reports whether the name at token i has the suffix of its type
// without a suffix, and is the same variable without it.
func (s *nameScan) isDefault(i int) bool {
	base, suffix := s.split(i)
	if suffix == 0 || s.otherName[base] || isReservedWord(base) {
		return false
	}
	array := s.typeOf(i+1) == lexer.TOKEN_LPAREN || s.bareArrays[i]
	if !array && s.isConst(base, s.scopes[i]) {
		return true
	}
	typed := s.declaredAs(declKey{base, array}, s.scopes[i], suffix)
	if typed == 0 {
		typed = s.defaultOf(base)
	}
	return suffix == typed
}

// isConst reports whether the name without suffix is a constant in scope. A
// parameter or a DIM in a procedure hides a constant of the main program.
func (s *nameScan) isConst(name string, scope *typedNames) bool {
	return scope.consts[name] || s.main.consts[name] && (scope == s.main || !scope.scalars[name])
}

// declaredAs returns the value of typedNames for a name in scope that is written
// with suffix.
func (s *nameScan) declaredAs(key declKey, scope *typedNames, suffix byte) byte {
	if typed, ok := scope.decls[key]; ok {
		return typed
	}
	for _, k := range scope.shared {
		if k.name == key.name && s.main.decls[key] != 0 && (k.suffix == 0 || k.suffix == suffix) {
			return s.main.decls[key]
		}
	}
	if typed := s.mainShared[key]; typed != 0 {
		return typed
	}
	if scope.seesMain {
		return s.main.decls[key]
	}
	return 0
}

// isReservedWord reports whether the upper-cased name without suffix has a
// meaning of its own, with or without a dollar sign.
func isReservedWord(name string) bool {
	switch name {
	case "SLEEP", "DYNAMIC", "SEG", "ERADR", "FREEFILE":
		return true
	}
	return lexer.LookupIdent(name) != lexer.TOKEN_IDENTIFIER || isBuiltinFunction(name) || isBuiltinFunction(name+"$")
}

// withTypeOf converts the value of a constant to the type of the suffix in its
// name as it is written in the source. The suffix may be dropped, and a
// constant without a suffix has the type of its value.
func withTypeOf(raw, name string, value ast.Expression) ast.Expression {
	convert := map[byte]string{'%': "CINT", '&': "CLNG", '!': "CSNG", '#': "CDBL"}
	if raw == "" || len(raw) == len(name) || value == nil {
		return value
	}
	if fn := convert[raw[len(raw)-1]]; fn != "" {
		return &ast.FunctionCall{BasePos: value.Pos(), Name: fn, Args: []ast.Expression{value}}
	}
	return value
}
