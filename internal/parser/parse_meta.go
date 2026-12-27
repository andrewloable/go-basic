package parser

import (
	"math"
	"strconv"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/lexer"
)

// ---------------------------------------------------------------------------
// Metacommands ($IF, $INCLUDE, ...) and named constants (%NAME = value)
//
// Conditional compilation is resolved while parsing: the tokens of a branch
// that is not taken are thrown away, so no later phase ever sees them.
// ---------------------------------------------------------------------------

// metaIf is one open $IF.
type metaIf struct {
	pos      ast.Position // position of the $IF, for the error at the end of the file
	elseSeen bool
}

// curIsMeta reports whether the current token is a recognised metacommand.
func (p *Parser) curIsMeta() bool {
	switch p.curToken.Type {
	case lexer.TOKEN_META_DYNAMIC, lexer.TOKEN_META_STATIC, lexer.TOKEN_META_INCLUDE,
		lexer.TOKEN_META_IF, lexer.TOKEN_META_ELSEIF, lexer.TOKEN_META_ELSE,
		lexer.TOKEN_META_ENDIF, lexer.TOKEN_META_COM, lexer.TOKEN_META_SOUND,
		lexer.TOKEN_META_STACK, lexer.TOKEN_META_SEGMENT, lexer.TOKEN_META_INLINE,
		lexer.TOKEN_META_EVENT:
		return true
	}
	return false
}

// parseMeta handles one metacommand line. It produces no statement. After a
// condition that is false the parser continues behind the next branch line
// ($ELSEIF, $ELSE, $ENDIF) that applies.
func (p *Parser) parseMeta() {
	switch p.curToken.Type {
	case lexer.TOKEN_META_IF:
		p.metaIfs = append(p.metaIfs, metaIf{pos: p.curPos()})
		if !p.parseMetaCondition() {
			p.skipMetaBranch(false)
		}
	case lexer.TOKEN_META_ELSEIF, lexer.TOKEN_META_ELSE:
		if len(p.metaIfs) == 0 {
			p.addError("%s without $IF", p.curToken.Literal)
			break
		}
		// The parser reached this line by parsing the branch before it, so
		// that branch was taken and the rest up to $ENDIF is not.
		p.skipMetaBranch(true)
	case lexer.TOKEN_META_ENDIF:
		if len(p.metaIfs) == 0 {
			p.addError("$ENDIF without $IF")
			break
		}
		p.metaIfs = p.metaIfs[:len(p.metaIfs)-1]
	case lexer.TOKEN_META_DYNAMIC:
		p.dynamic = true
	case lexer.TOKEN_META_STATIC:
		p.dynamic = false
	case lexer.TOKEN_META_INCLUDE:
		// Ignoring this one would lose code.
		p.addError("$INCLUDE is not supported")
	case lexer.TOKEN_DOLLAR:
		// The lexer recognises metacommands only at the start of a line.
		switch word := strings.ToUpper(p.peekToken.Literal); word {
		case "IF", "ELSEIF", "ELSE", "ENDIF", "INCLUDE":
			p.addError("$%s must be the first statement of the line", word)
		}
	}
	// All other metacommands have no equivalent in the generated program.
	p.skipToEndOfLine()
}

// skipMetaBranch throws tokens away until the innermost open $IF continues
// with a branch that is compiled, or ends. With taken set, an earlier branch
// was compiled, so only $ENDIF ends the skipping. The current token may be the
// branch line itself.
func (p *Parser) skipMetaBranch(taken bool) {
	top := &p.metaIfs[len(p.metaIfs)-1]
	p.skipping = true
	defer func() { p.skipping = false }()
	depth := 0 // complete $IF blocks inside the skipped text
	for ; !p.curTokenIs(lexer.TOKEN_EOF); p.nextToken() {
		switch p.curToken.Type {
		case lexer.TOKEN_META_IF:
			depth++
		case lexer.TOKEN_META_ENDIF:
			if depth == 0 {
				p.metaIfs = p.metaIfs[:len(p.metaIfs)-1]
				return
			}
			depth--
		case lexer.TOKEN_META_ELSEIF, lexer.TOKEN_META_ELSE:
			if depth > 0 {
				continue
			}
			if top.elseSeen {
				p.addError("%s after $ELSE", p.curToken.Literal)
				continue
			}
			isElse := p.curTokenIs(lexer.TOKEN_META_ELSE)
			top.elseSeen = isElse
			if !taken && (isElse || p.parseMetaCondition()) {
				return
			}
		}
	}
}

// parseMetaCondition evaluates the condition after $IF or $ELSEIF. A named
// constant that is not defined counts as 0 here, so that "$IF %DEBUG" works
// as a switch that is off by default.
func (p *Parser) parseMetaCondition() bool {
	name := p.curToken.Literal
	if p.peekTokenIs(lexer.TOKEN_EOL) || p.peekTokenIs(lexer.TOKEN_EOF) || p.peekTokenIs(lexer.TOKEN_COMMENT) {
		p.addError("%s without condition", name)
		p.nextToken() // skip $IF / $ELSEIF
		return false
	}
	p.nextToken() // skip $IF / $ELSEIF
	pos := p.curPos()
	p.inMetaCond = true
	v, ok := evalConst(p.parseExpression(PREC_LOWEST))
	p.inMetaCond = false
	if !ok {
		p.addErrorAt(pos, "%s condition is not a constant integer expression", name)
	}
	return ok && v != 0
}

// parseNamedConst parses %NAME = value. The constant exists only in the
// parser: every use is replaced by the value.
func (p *Parser) parseNamedConst() {
	p.nextToken() // skip %
	name, ok := p.namedConstName()
	if !ok || !p.peekTokenIs(lexer.TOKEN_EQ) {
		p.addError("expected %%NAME = value")
		p.skipToEndOfLine()
		return
	}
	p.nextToken() // skip name
	p.nextToken() // skip =
	pos := p.curPos()
	v, ok := evalConst(p.parseExpression(PREC_LOWEST))
	if !ok {
		p.addErrorAt(pos, "value of %%%s is not a constant integer expression", name)
	}
	p.namedConsts[name] = v
}

// parseNamedConstUse parses %NAME in an expression.
func (p *Parser) parseNamedConstUse() ast.Expression {
	pos := p.curPos()
	p.nextToken() // skip %
	name, ok := p.namedConstName()
	if !ok {
		p.addErrorAt(pos, "expected a constant name after %%")
		return nil
	}
	v, ok := p.namedConsts[name]
	if !ok && !p.inMetaCond {
		p.addErrorAt(pos, "undefined named constant %%%s", name)
	}
	p.nextToken() // skip name

	abs := math.Abs(float64(v))
	lit := &ast.NumberLiteral{BasePos: pos, Value: abs, OriginalText: strconv.FormatFloat(abs, 'f', -1, 64), NumType: ast.NumInt}
	if v < math.MinInt16 || v > math.MaxInt16 {
		lit.NumType = ast.NumLong
	}
	if v < 0 {
		// The same tree as for a negative number in the source. A literal with
		// a negative value would turn -%N into "--1", which is not valid Go.
		return &ast.UnaryExpr{BasePos: pos, Operator: "-", Operand: lit}
	}
	return lit
}

// namedConstName returns the current token as the upper-case name of a named
// constant. Keywords are valid names, because the % sets them apart.
func (p *Parser) namedConstName() (string, bool) {
	s := strings.ToUpper(p.curToken.Literal)
	ok := s != "" && s[0] >= 'A' && s[0] <= 'Z' && !p.curTokenIs(lexer.TOKEN_STRING)
	return s, ok
}

// evalConst evaluates an integer expression at compile time. It returns false
// if the expression contains anything that is not constant.
func evalConst(expr ast.Expression) (int64, bool) {
	switch e := expr.(type) {
	case *ast.NumberLiteral:
		return int64(e.Value), e.Value == math.Trunc(e.Value) && math.Abs(e.Value) < 1<<53
	case *ast.GroupExpr:
		return evalConst(e.Inner)
	case *ast.UnaryExpr:
		v, ok := evalConst(e.Operand)
		switch strings.ToUpper(e.Operator) {
		case "-":
			return -v, ok
		case "NOT":
			return ^v, ok
		}
	case *ast.BinaryExpr:
		l, okL := evalConst(e.Left)
		r, okR := evalConst(e.Right)
		if !okL || !okR {
			return 0, false
		}
		switch strings.ToUpper(e.Operator) {
		case "+":
			return l + r, true
		case "-":
			return l - r, true
		case "*":
			return l * r, true
		case "AND":
			return l & r, true
		case "OR":
			return l | r, true
		case "XOR":
			return l ^ r, true
		case "\\", "MOD":
			if r == 0 {
				return 0, false
			}
			if e.Operator == "\\" {
				return l / r, true
			}
			return l % r, true
		case "=":
			return basicBool(l == r), true
		case "<>":
			return basicBool(l != r), true
		case "<":
			return basicBool(l < r), true
		case ">":
			return basicBool(l > r), true
		case "<=":
			return basicBool(l <= r), true
		case ">=":
			return basicBool(l >= r), true
		}
	}
	return 0, false
}

// basicBool returns the BASIC truth value: -1 or 0.
func basicBool(b bool) int64 {
	if b {
		return -1
	}
	return 0
}
