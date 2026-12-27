package parser

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/lexer"
)

// parseIfStatement handles both the single-line and block forms of IF.
//
// The disambiguation between the two forms is made by looking at the token
// immediately after THEN:
//
//	IF cond THEN<EOL>   → block form  (THEN is the last token on the line,
//	                      apart from a comment)
//	IF cond THEN stmt   → single-line (THEN is followed by something else)
//
// A single token of lookahead (curToken after advancing past THEN) is enough
// to make this decision — a classic example of LL(1) parsing where one token
// of lookahead suffices for the grammar.
//
// The block form calls the general parseBlockUntil() helper to consume
// statements until ELSEIF, ELSE, or END is seen. parseBlockUntil() is the
// compiler's "read statements until you see a sentinel" workhorse and is
// used by all block-structured constructs (FOR, WHILE, DO, SUB, etc.).
func (p *Parser) parseIfStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip IF

	condition := p.parseExpression(PREC_LOWEST)
	p.skipCommaBeforeThen()

	if p.curTokenIs(lexer.TOKEN_THEN) {
		p.nextToken() // skip THEN
	} else if !p.curTokenIs(lexer.TOKEN_GOTO) { // IF cond GOTO n = IF cond THEN GOTO n
		p.addError("expected THEN, got %s", lexer.TokenName(p.curToken.Type))
		p.skipToEndOfLine()
		return nil
	}

	stmt := &ast.IfStatement{BasePos: pos, Condition: condition}

	// Determine if single-line or block IF
	if p.curTokenIs(lexer.TOKEN_EOL) || p.curTokenIs(lexer.TOKEN_EOF) || p.curTokenIs(lexer.TOKEN_COMMENT) {
		// Block IF
		p.openBlock(lexer.TOKEN_IF)
		stmt.ThenBlock = p.parseBlockUntil(lexer.TOKEN_ELSE, lexer.TOKEN_ELSEIF, lexer.TOKEN_END)

		// Parse ELSEIF clauses
		for p.curTokenIs(lexer.TOKEN_ELSEIF) {
			elseIfPos := p.curPos()
			p.nextToken() // skip ELSEIF
			elseIfCond := p.parseExpression(PREC_LOWEST)
			p.skipCommaBeforeThen()
			if p.curTokenIs(lexer.TOKEN_THEN) {
				p.nextToken() // skip THEN
			}
			if p.curTokenIs(lexer.TOKEN_EOL) {
				p.nextToken()
			}
			elseIfBody := p.parseBlockUntil(lexer.TOKEN_ELSE, lexer.TOKEN_ELSEIF, lexer.TOKEN_END)
			stmt.ElseIfClauses = append(stmt.ElseIfClauses, ast.ElseIfClause{
				BasePos: elseIfPos, Condition: elseIfCond, Body: elseIfBody,
			})
		}

		// Parse ELSE block
		if p.curTokenIs(lexer.TOKEN_ELSE) {
			p.nextToken() // skip ELSE
			if p.curTokenIs(lexer.TOKEN_EOL) {
				p.nextToken()
			}
			stmt.ElseBlock = p.parseBlockUntil(lexer.TOKEN_END)
		}

		p.closeBlock(pos, "IF without END IF")
	} else {
		// Single-line IF
		stmt.IsSingleLine = true
		stmt.ThenBlock = p.parseInlineStatements()

		if p.curTokenIs(lexer.TOKEN_ELSE) {
			p.nextToken() // skip ELSE
			stmt.ElseBlock = p.parseInlineStatements()
		}
	}

	return stmt
}

// skipCommaBeforeThen accepts IF A = 1, THEN.
func (p *Parser) skipCommaBeforeThen() {
	if p.curTokenIs(lexer.TOKEN_COMMA) && (p.peekTokenIs(lexer.TOKEN_THEN) || p.peekTokenIs(lexer.TOKEN_GOTO)) {
		p.nextToken()
	}
}

// parseInlineStatements reads one branch of a single-line IF: every
// colon-separated statement up to ELSE, a comment, or the end of the line.
// A branch that starts with a line number is an implicit GOTO (THEN 50).
//
// ELSE is left for the caller, so in nested single-line IFs it binds to the
// nearest IF.
func (p *Parser) parseInlineStatements() []ast.Statement {
	var stmts []ast.Statement
	if p.curTokenIs(lexer.TOKEN_INTEGER) {
		stmts = append(stmts, &ast.GotoStatement{BasePos: p.curPos(), Target: p.curToken.Literal})
		p.nextToken()
		p.expectStatementEnd(len(p.errors))
	}
	for {
		if p.curTokenIs(lexer.TOKEN_COLON) {
			p.nextToken()
			continue
		}
		if p.atStatementEnd() {
			return stmts
		}
		if s := p.parseWholeStatement(); s != nil {
			stmts = append(stmts, s)
		}
		p.rejectPendingNext()
	}
}

// parseForStatement handles FOR counter = start TO end [STEP step] … NEXT.
//
// The grammar is rigid — the tokens appear in a fixed order — making this a
// straightforward example of recursive-descent parsing where each token is
// consumed with a specific expectation. Any deviation from the expected order
// triggers an error and bails out via skipToEndOfLine().
//
// Step is parsed only when the optional STEP keyword is present. When absent,
// Step is left as nil in the ForStatement node; the code generator substitutes
// the default value of 1 at emit time.
//
// After the body is parsed, NEXT [counter] is consumed. The optional counter
// name after NEXT (e.g. "NEXT i") is a BASIC readability convention; the
// parser checks that it is the counter of the innermost open FOR.
func (p *Parser) parseForStatement() ast.Statement {
	pos := p.curPos()
	errs := len(p.errors)
	p.nextToken() // skip FOR

	if !p.curTokenIs(lexer.TOKEN_IDENTIFIER) {
		p.addError("expected identifier after FOR")
		p.skipToEndOfLine()
		return nil
	}

	counter := p.parseIdentifierAsIdent()
	if _, _, isField := p.splitRecord(counter.Name); isField {
		p.addErrorAt(counter.BasePos, "the variable of FOR cannot be a field of a TYPE")
	}
	if !p.curTokenIs(lexer.TOKEN_EQ) {
		p.addError("expected = after FOR variable")
		p.skipToEndOfLine()
		return nil
	}
	p.nextToken() // skip =

	start := p.parseExpression(PREC_LOWEST)

	if !p.curTokenIs(lexer.TOKEN_TO) {
		p.addError("expected TO in FOR statement")
		p.skipToEndOfLine()
		return nil
	}
	p.nextToken() // skip TO

	end := p.parseExpression(PREC_LOWEST)

	var step ast.Expression
	if p.curTokenIs(lexer.TOKEN_STEP) {
		p.nextToken() // skip STEP
		step = p.parseExpression(PREC_LOWEST)
	}

	p.expectStatementEnd(errs)

	p.openBlock(lexer.TOKEN_NEXT)
	p.forCounters = append(p.forCounters, counter)
	defer func(n int) { p.forCounters = p.forCounters[:n] }(len(p.forCounters) - 1)
	body := p.parseBlockUntil(lexer.TOKEN_NEXT)
	p.openBlocks = p.openBlocks[:len(p.openBlocks)-1]

	// Consume NEXT [counter {, counter}]
	if p.pendingNext > 0 {
		p.pendingNext-- // closed by the NEXT list of an inner loop
	} else if p.curTokenIs(lexer.TOKEN_NEXT) {
		p.nextToken() // skip NEXT
		if p.curTokenIs(lexer.TOKEN_IDENTIFIER) {
			p.checkNextName(0)
			p.nextToken() // skip optional counter name
			for p.curTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken() // skip comma
				if !p.curTokenIs(lexer.TOKEN_IDENTIFIER) {
					p.addError("expected identifier after , in NEXT")
					break
				}
				p.pendingNext++
				p.checkNextName(p.pendingNext)
				p.nextToken() // skip counter name of an outer loop
			}
		}
	} else {
		p.addErrorAt(pos, "FOR without NEXT")
	}

	return &ast.ForStatement{
		BasePos: pos, Counter: counter, Start: start, End: end, Step: step, Body: body,
	}
}

// checkNextName reports the current name of a NEXT list if it is not the counter
// of its FOR, which has depth other loops inside. rejectPendingNext reports a
// name without any loop.
func (p *Parser) checkNextName(depth int) {
	i := len(p.forCounters) - 1 - depth
	if i < 0 {
		return
	}
	if c := p.forCounters[i]; !strings.EqualFold(p.curToken.Literal, c.Name+c.TypeSuffix) {
		p.addError("NEXT without FOR: the open loop has the counter %s", c.Name+c.TypeSuffix)
	}
}

// rejectPendingNext reports the names of a NEXT list that are left over where
// no FOR loop is open.
func (p *Parser) rejectPendingNext() {
	if p.pendingNext > 0 {
		p.addError("NEXT without FOR")
		p.pendingNext = 0
	}
}

func (p *Parser) parseWhileStatement() ast.Statement {
	pos := p.curPos()
	errs := len(p.errors)
	p.nextToken() // skip WHILE

	condition := p.parseExpression(PREC_LOWEST)
	p.expectStatementEnd(errs)

	p.openBlock(lexer.TOKEN_WEND)
	body := p.parseBlockUntil(lexer.TOKEN_WEND)
	p.closeBlock(pos, "WHILE without WEND")

	return &ast.WhileStatement{BasePos: pos, Condition: condition, Body: body}
}

func (p *Parser) parseDoLoopStatement() ast.Statement {
	pos := p.curPos()
	errs := len(p.errors)
	p.nextToken() // skip DO

	stmt := &ast.DoLoopStatement{BasePos: pos}

	// Check for DO WHILE / DO UNTIL (top-tested)
	if p.curTokenIs(lexer.TOKEN_WHILE) {
		stmt.TestAtTop = true
		p.nextToken()
		stmt.Condition = p.parseExpression(PREC_LOWEST)
	} else if p.curTokenIs(lexer.TOKEN_UNTIL) {
		stmt.TestAtTop = true
		stmt.IsUntil = true
		p.nextToken()
		stmt.Condition = p.parseExpression(PREC_LOWEST)
	}

	p.expectStatementEnd(errs)

	p.openBlock(lexer.TOKEN_LOOP)
	stmt.Body = p.parseBlockUntil(lexer.TOKEN_LOOP)

	if p.closeBlock(pos, "DO without LOOP") {
		// Check for LOOP WHILE / LOOP UNTIL (bottom-tested)
		if !stmt.TestAtTop {
			if p.curTokenIs(lexer.TOKEN_WHILE) {
				p.nextToken()
				stmt.Condition = p.parseExpression(PREC_LOWEST)
			} else if p.curTokenIs(lexer.TOKEN_UNTIL) {
				stmt.IsUntil = true
				p.nextToken()
				stmt.Condition = p.parseExpression(PREC_LOWEST)
			}
		}
	}

	return stmt
}

func (p *Parser) parseSelectCaseStatement() ast.Statement {
	pos := p.curPos()
	errs := len(p.errors)
	p.nextToken() // skip SELECT

	if p.curTokenIs(lexer.TOKEN_CASE) {
		p.nextToken() // skip CASE
	}

	testExpr := p.parseExpression(PREC_LOWEST)
	p.expectStatementEnd(errs)
	p.openBlock(lexer.TOKEN_SELECT)

	// Only comments, metacommands and line numbers can stand before the first
	// CASE. They are dropped, so a jump to such a line number is an undefined
	// label.
	for _, s := range p.parseBlockUntil(lexer.TOKEN_CASE, lexer.TOKEN_END) {
		switch s.(type) {
		case *ast.RemStatement, *ast.LineNumberStatement, *ast.LabelStatement:
			continue
		}
		p.addErrorAt(s.Pos(), "expected CASE after SELECT CASE")
		break
	}

	stmt := &ast.SelectCaseStatement{BasePos: pos, TestExpr: testExpr}

	for p.curTokenIs(lexer.TOKEN_CASE) {
		errs := len(p.errors)
		p.nextToken() // skip CASE

		if p.curTokenIs(lexer.TOKEN_ELSE) {
			p.nextToken() // skip ELSE
			p.expectStatementEnd(errs)
			stmt.ElseBlock = p.parseBlockUntil(lexer.TOKEN_CASE, lexer.TOKEN_END)
			continue
		}

		clause := ast.CaseClause{BasePos: p.curPos()}
		clause.Values = p.parseCaseValues()
		p.expectStatementEnd(errs)

		clause.Body = p.parseBlockUntil(lexer.TOKEN_CASE, lexer.TOKEN_END)
		stmt.Cases = append(stmt.Cases, clause)
	}

	p.closeBlock(pos, "SELECT without END SELECT")

	return stmt
}

func (p *Parser) parseCaseValues() []ast.CaseValue {
	var values []ast.CaseValue

	for {
		cv := ast.CaseValue{BasePos: p.curPos()}

		isWord := p.curTokenIs(lexer.TOKEN_IS)
		if isWord {
			p.nextToken()
		}
		if p.joinRelational(); isWord || p.isRelational() {
			// CASE IS > value, or CASE > value
			if !p.isRelational() {
				p.addError("expected =, <>, <, >, <= or >= after CASE IS, got %q", p.curToken.Literal)
				p.skipToEndOfLine()
				break
			}
			cv.IsComparison = true
			cv.Comparison = p.curToken.Literal
			p.nextToken() // skip operator
			cv.Value = p.parseExpression(PREC_LOWEST)
		} else {
			cv.Value = p.parseExpression(PREC_LOWEST)
			// Check for TO (range)
			if p.curTokenIs(lexer.TOKEN_TO) {
				cv.IsRange = true
				p.nextToken() // skip TO
				cv.EndValue = p.parseExpression(PREC_LOWEST)
			}
		}

		values = append(values, cv)

		if !p.curTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken() // skip comma
	}

	return values
}

func (p *Parser) parseGotoStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip GOTO
	target := p.parseJumpTarget()
	return &ast.GotoStatement{BasePos: pos, Target: target}
}

func (p *Parser) parseGosubStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip GOSUB
	target := p.parseJumpTarget()
	return &ast.GosubStatement{BasePos: pos, Target: target}
}

func (p *Parser) parseReturnStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip RETURN
	if p.curTokenIs(lexer.TOKEN_IDENTIFIER) || p.curTokenIs(lexer.TOKEN_INTEGER) {
		p.addErrorAt(pos, "RETURN with a label is not supported")
		p.skipToEndOfLine()
	}
	return &ast.ReturnStatement{BasePos: pos}
}

func (p *Parser) parseExitStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip EXIT
	exitType := strings.ToUpper(p.curToken.Literal)
	if _, ok := exitBlocks[exitType]; !ok {
		p.addErrorAt(pos, "expected FOR, DO, WHILE, LOOP, SELECT, IF, SUB, FUNCTION or DEF after EXIT")
		p.skipToEndOfLine()
		return nil
	}
	p.checkExit(pos, exitType)
	p.nextToken()
	return &ast.ExitStatement{BasePos: pos, ExitType: exitType}
}

func (p *Parser) parseEndStatement() ast.Statement {
	pos := p.curPos()
	if p.isEndBlock() {
		// The parsers of the open blocks handle their own END.
		word := strings.ToUpper(p.peekToken.Literal)
		p.addError("END %s without %s", word, word)
		p.nextToken() // skip END
		p.nextToken() // skip the block keyword
		return nil
	}
	p.nextToken() // skip END

	return &ast.EndStatement{BasePos: pos}
}
