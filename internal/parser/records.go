package parser

import (
	"strings"

	"github.com/loabletech/go-basic/internal/ast"
	"github.com/loabletech/go-basic/internal/lexer"
)

// ---------------------------------------------------------------------------
// Variables of a TYPE
//
// A dot is legal in a plain BASIC name, so the lexer reads both my.var and the
// field P.X as one name. P.X is a field if P is declared AS a TYPE in the
// current scope. The declarations of the main program are found before parsing,
// because a SUB can stand before the DIM SHARED of a variable that it uses.
// ---------------------------------------------------------------------------

type recordNames struct {
	types  map[string]bool // names of TYPE blocks; all names here are upper case
	main   map[string]bool // record variables of the main program
	shared map[string]bool // those that every SUB and FUNCTION sees

	// proc holds the variables that the current procedure declares, true for
	// records; nil in the main program. seesMain is true in a DEF FN.
	proc     map[string]bool
	seesMain bool
}

// scanRecords finds the TYPE names and the record variables of the main
// program. l is a copy of the lexer, so the parser does not lose tokens.
func scanRecords(l lexer.Lexer) recordNames {
	recs := recordNames{types: map[string]bool{}, main: map[string]bool{}, shared: map[string]bool{}}
	tokens := l.AllTokens()
	for i := 1; i < len(tokens); i++ {
		if tokens[i-1].Type == lexer.TOKEN_TYPE {
			recs.types[strings.ToUpper(tokens[i].Literal)] = true
		}
	}
	inProc := false
	prev := lexer.TOKEN_EOL
	for i := 0; i < len(tokens); i++ {
		switch t := tokens[i].Type; t {
		case lexer.TOKEN_SUB, lexer.TOKEN_FUNCTION:
			if prev != lexer.TOKEN_DECLARE && prev != lexer.TOKEN_EXIT {
				inProc = prev != lexer.TOKEN_END
			}
		case lexer.TOKEN_DIM, lexer.TOKEN_COMMON, lexer.TOKEN_STATIC:
			if !inProc {
				i = recs.scanDecls(tokens, i)
			}
		}
		prev = tokens[i].Type
	}
	return recs
}

// scanDecls records the variables of the declaration that starts at tokens[i]
// and returns the index of its last token.
func (r *recordNames) scanDecls(tokens []lexer.Token, i int) int {
	name, shared, array, depth := "", false, false, 0
	for ; i+1 < len(tokens) && !isStatementEnd(tokens[i+1].Type); i++ {
		switch t := tokens[i+1]; {
		case t.Type == lexer.TOKEN_LPAREN:
			depth++
			array = true
		case t.Type == lexer.TOKEN_RPAREN:
			depth--
		case depth > 0:
		case t.Type == lexer.TOKEN_COMMA:
			array = false
		case t.Type == lexer.TOKEN_SHARED:
			shared = true
		case t.Type == lexer.TOKEN_AS:
			if i+2 < len(tokens) && !array && r.types[strings.ToUpper(tokens[i+2].Literal)] {
				r.main[name] = true
				r.shared[name] = r.shared[name] || shared
			}
		default:
			name = strings.ToUpper(t.Literal)
		}
	}
	return i
}

// isRecord reports whether name is a record variable in the current scope.
func (p *Parser) isRecord(name string) bool {
	key := strings.ToUpper(name)
	if p.recs.proc == nil {
		return p.recs.main[key]
	}
	if record, declared := p.recs.proc[key]; declared {
		return record
	}
	if p.recs.seesMain {
		return p.recs.main[key]
	}
	return p.recs.shared[key]
}

// declareRecord notes a declaration in a procedure. An array is no record: its
// elements are.
func (p *Parser) declareRecord(name, asType string, array bool) {
	if p.recs.proc != nil && !array {
		p.recs.proc[strings.ToUpper(name)] = p.recs.types[asType]
	}
}

// shareRecord notes SHARED name without a type: the main program has it.
func (p *Parser) shareRecord(name string) {
	if p.recs.proc != nil {
		p.recs.proc[strings.ToUpper(name)] = p.recs.main[strings.ToUpper(name)]
	}
}

// enterProc starts the scope of a procedure and returns the function that ends
// it.
func (p *Parser) enterProc(params []ast.Parameter, seesMain bool) (leave func()) {
	proc, sees := p.recs.proc, p.recs.seesMain
	p.recs.proc, p.recs.seesMain = make(map[string]bool), seesMain
	for _, param := range params {
		p.declareRecord(param.Name, param.Type, param.IsArray)
	}
	return func() { p.recs.proc, p.recs.seesMain = proc, sees }
}

// splitRecord splits the name P.X or P.X.Y of a field of the record P.
func (p *Parser) splitRecord(name string) (record, fields string, ok bool) {
	record, fields, ok = strings.Cut(name, ".")
	if !ok || fields == "" || !p.isRecord(record) {
		return "", "", false
	}
	return p.spell(record), fields, true
}

// fieldAccess builds the node for a field of object. fields has more than one
// name, separated by dots, for a record in a record.
func (p *Parser) fieldAccess(object ast.Expression, fields string) *ast.FieldAccessExpression {
	first, rest, nested := strings.Cut(fields, ".")
	fa := &ast.FieldAccessExpression{BasePos: object.Pos(), Object: object, Field: p.spell(first)}
	if nested {
		return p.fieldAccess(fa, rest)
	}
	return fa
}

// isWord reports whether the token literal s is a name or a keyword.
func isWord(s string) bool {
	return s != "" && (s[0] >= 'A' && s[0] <= 'Z' || s[0] >= 'a' && s[0] <= 'z')
}
