package parser

import (
	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/lexer"
)

// parseWholeStatement parses one statement and checks that nothing follows it.
// Only a label or a line number can stand directly before another statement.
func (p *Parser) parseWholeStatement() ast.Statement {
	errs := len(p.errors)
	// A label token includes its colon, which also separates "SLEEP: CLS".
	isLabel := p.curTokenIs(lexer.TOKEN_LABEL)
	stmt := p.parseStatement()
	if isLabel {
		return stmt
	}
	if _, ok := stmt.(*ast.LineNumberStatement); ok {
		return stmt
	}
	if len(p.errors) > errs && p.atOpenBlockEnd() {
		return stmt // an unclosed inner block stopped at the end of an outer one
	}
	p.expectStatementEnd(errs)
	return stmt
}

// expectStatementEnd reports extra text after a statement, or after the first
// line of a block, and skips it. errs is the number of errors before the
// statement: when the statement itself has an error, the text is only skipped.
func (p *Parser) expectStatementEnd(errs int) {
	if p.atStatementEnd() {
		return
	}
	if len(p.errors) == errs {
		p.addError("expected end of statement, got %s (%q)", lexer.TokenName(p.curToken.Type), p.curToken.Literal)
	}
	p.skipToEndOfLine()
}

// parseStaticMark parses the STATIC after the parameters of a SUB, FUNCTION or
// DEF FN. It becomes the first statement of the body: a STATIC statement with
// an empty name, which means all variables.
func (p *Parser) parseStaticMark() []ast.Statement {
	if !p.curTokenIs(lexer.TOKEN_STATIC) {
		return nil
	}
	pos := p.curPos()
	p.nextToken() // skip STATIC
	return []ast.Statement{&ast.ScopeStatement{BasePos: pos, Modifier: "STATIC", Variables: []string{""}}}
}

// parseJumpTarget reads the label or line number of a GOTO or GOSUB.
func (p *Parser) parseJumpTarget() string {
	if !p.curTokenIs(lexer.TOKEN_IDENTIFIER) && !p.curTokenIs(lexer.TOKEN_INTEGER) {
		p.addError("expected a label or line number, got %s", lexer.TokenName(p.curToken.Type))
		p.skipToEndOfLine()
		return ""
	}
	target := p.curToken.Literal
	p.nextToken()
	return target
}

// openBlock records that a block is open until closer: NEXT, WEND, LOOP, or
// the keyword after END.
func (p *Parser) openBlock(closer lexer.TokenType) {
	p.openBlocks = append(p.openBlocks, closer)
}

// closeBlock ends the innermost block and skips its closing keywords. When
// they are missing it reports msg at pos, the start of the block, and returns
// false.
func (p *Parser) closeBlock(pos ast.Position, msg string) bool {
	closer := p.openBlocks[len(p.openBlocks)-1]
	p.openBlocks = p.openBlocks[:len(p.openBlocks)-1]
	if p.blockEnd() != closer {
		p.addErrorAt(pos, "%s", msg)
		return false
	}
	if p.curTokenIs(lexer.TOKEN_END) {
		p.nextToken() // skip END
	}
	p.nextToken() // skip the closing keyword
	return true
}

// blockEnd returns the closer (see openBlock) at the current position, or
// TOKEN_EOF when there is none.
func (p *Parser) blockEnd() lexer.TokenType {
	switch t := p.curToken.Type; t {
	case lexer.TOKEN_NEXT, lexer.TOKEN_WEND, lexer.TOKEN_LOOP:
		return t
	case lexer.TOKEN_END:
		if p.isEndBlock() {
			return p.peekToken.Type
		}
	}
	return lexer.TOKEN_EOF
}

// atOpenBlockEnd reports whether the current token closes any open block.
func (p *Parser) atOpenBlockEnd() bool {
	end := p.blockEnd()
	for _, closer := range p.openBlocks {
		if closer == end {
			return true
		}
	}
	return false
}
