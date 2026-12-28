package parser

import (
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/lexer"
)

func (p *Parser) parseOnStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip ON

	// ON ERROR GOTO target
	if p.curTokenIs(lexer.TOKEN_ERROR) {
		p.nextToken() // skip ERROR
		if p.curTokenIs(lexer.TOKEN_GOTO) {
			p.nextToken() // skip GOTO
			target := p.parseJumpTarget()
			return &ast.OnErrorGotoStatement{BasePos: pos, Target: target}
		}
	}

	// Peek ahead: if a known event keyword (KEY, TIMER, STRIG, etc.) is followed
	// by LPAREN or directly GOSUB/GOTO with a single target, it is an event handler.
	// Otherwise treat as computed ON expr GOTO/GOSUB target1[, target2, ...].
	eventKeywords := map[string]bool{
		"KEY": true, "TIMER": true, "STRIG": true, "PLAY": true, "PEN": true,
		"COM": true, "UEVENT": true,
	}
	candidate := strings.ToUpper(p.curToken.Literal)
	if eventKeywords[candidate] {
		eventType := candidate
		p.nextToken()
		var eventParam ast.Expression
		if p.curTokenIs(lexer.TOKEN_LPAREN) {
			p.nextToken()
			eventParam = p.parseExpression(PREC_LOWEST)
			p.closeParen()
		}
		if p.curTokenIs(lexer.TOKEN_GOSUB) {
			p.nextToken()
			target := p.parseJumpTarget()
			p.addErrorAt(pos, "ON %s is not supported", eventType)
			return &ast.OnEventGosubStatement{
				BasePos: pos, EventType: eventType, EventParam: eventParam, Target: target,
			}
		}
	}

	// Computed ON expr GOTO/GOSUB target1, target2, ...
	expr := p.parseExpression(PREC_LOWEST)
	if p.curTokenIs(lexer.TOKEN_GOTO) {
		p.nextToken() // skip GOTO
		targets := p.parseTargetList()
		return &ast.OnComputedGotoStatement{BasePos: pos, Expr: expr, Targets: targets}
	}
	if p.curTokenIs(lexer.TOKEN_GOSUB) {
		p.nextToken() // skip GOSUB
		targets := p.parseTargetList()
		return &ast.OnComputedGosubStatement{BasePos: pos, Expr: expr, Targets: targets}
	}

	p.addError("expected GOTO or GOSUB after ON expression")
	p.skipToEndOfLine()
	return nil
}

// parseTargetList parses a comma-separated list of GOTO/GOSUB targets (labels or line numbers).
func (p *Parser) parseTargetList() []string {
	var targets []string
	if p.atStatementEnd() {
		p.addError("expected a label or line number")
	}
	for !p.atStatementEnd() {
		targets = append(targets, p.parseJumpTarget())
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
		} else {
			break
		}
	}
	return targets
}

func (p *Parser) parseResumeStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip RESUME

	resumeType := ""
	if p.curTokenIs(lexer.TOKEN_NEXT) {
		resumeType = "NEXT"
		p.nextToken()
	} else if p.curTokenIs(lexer.TOKEN_IDENTIFIER) || p.curTokenIs(lexer.TOKEN_INTEGER) {
		if p.curToken.Literal != "0" { // RESUME 0 is RESUME
			resumeType = p.curToken.Literal
		}
		p.nextToken()
	}

	return &ast.ResumeStatement{BasePos: pos, Type: resumeType}
}

func (p *Parser) parseErrorStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip ERROR
	code := p.parseExpression(PREC_LOWEST)
	return &ast.ErrorStatement{BasePos: pos, Code: code}
}

func (p *Parser) parseOpenStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip OPEN

	filename := p.parseExpression(PREC_LOWEST)
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		return p.parseOldOpen(pos, filename)
	}

	mode := ""
	if p.curTokenIs(lexer.TOKEN_FOR) {
		p.nextToken() // skip FOR
		mode = strings.ToUpper(p.curToken.Literal)
		switch mode {
		case "INPUT", "OUTPUT", "APPEND", "RANDOM", "BINARY":
			p.nextToken()
		default:
			p.addError("OPEN mode must be INPUT, OUTPUT, APPEND, RANDOM or BINARY, not %q", p.curToken.Literal)
			p.skipToEndOfLine()
			return nil
		}
	}
	access := ""
	if p.curWord("ACCESS") {
		p.nextToken()
		access = p.parseReadWrite()
	}
	if p.curWord("SHARED") { // no other program uses the file: no effect
		p.nextToken()
	} else if p.curWord("LOCK") {
		p.nextToken()
		p.parseReadWrite()
	}
	p.require(lexer.TOKEN_AS, "AS")

	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken() // skip optional #
	}

	fileNum := p.parseExpression(PREC_LOWEST)

	var recLen ast.Expression
	if p.curTokenIs(lexer.TOKEN_LEN_KW) {
		p.nextToken() // skip LEN
		if p.curTokenIs(lexer.TOKEN_EQ) {
			p.nextToken() // skip =
		}
		recLen = p.parseExpression(PREC_LOWEST)
	}

	return &ast.OpenStatement{
		BasePos: pos, Filename: filename, Mode: mode, Access: access, FileNum: fileNum, RecLen: recLen,
	}
}

// curWord reports whether the current token is word, a keyword or not.
func (p *Parser) curWord(word string) bool {
	return !p.curTokenIs(lexer.TOKEN_STRING) && strings.EqualFold(p.curToken.Literal, word)
}

// parseReadWrite parses READ, WRITE or READ WRITE after ACCESS or LOCK.
func (p *Parser) parseReadWrite() string {
	var words []string
	for _, word := range []string{"READ", "WRITE"} {
		if p.curWord(word) {
			words = append(words, word)
			p.nextToken()
		}
	}
	if len(words) == 0 {
		p.addError("expected READ or WRITE, got %q", p.curToken.Literal)
	}
	return strings.Join(words, " ")
}

// parseOldOpen parses the rest of OPEN mode$, [#]number, name$ [, length].
func (p *Parser) parseOldOpen(pos ast.Position, modeExpr ast.Expression) ast.Statement {
	mode := ""
	if lit, ok := modeExpr.(*ast.StringLiteral); ok {
		modeExpr = nil
		mode = map[string]string{
			"I": "INPUT", "O": "OUTPUT", "A": "APPEND", "R": "RANDOM", "B": "BINARY",
		}[strings.ToUpper(lit.Value[:min(1, len(lit.Value))])] // the first letter counts
	}
	if mode == "" && modeExpr == nil {
		p.addError("OPEN mode must be \"I\", \"O\", \"A\", \"R\" or \"B\"")
		p.skipToEndOfLine()
		return nil
	}
	p.nextToken() // skip ,
	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken() // skip optional #
	}
	fileNum := p.parseExpression(PREC_LOWEST)
	if !p.curTokenIs(lexer.TOKEN_COMMA) {
		p.addError("expected , and a file name in OPEN")
		p.skipToEndOfLine()
		return nil
	}
	p.nextToken() // skip ,
	filename := p.parseExpression(PREC_LOWEST)
	var recLen ast.Expression
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken() // skip ,
		recLen = p.parseExpression(PREC_LOWEST)
	}
	return &ast.OpenStatement{
		BasePos: pos, Filename: filename, Mode: mode, ModeExpr: modeExpr, FileNum: fileNum, RecLen: recLen,
	}
}

func (p *Parser) parseCloseStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip CLOSE

	var fileNums []ast.Expression
	for !p.atStatementEnd() {
		if p.curTokenIs(lexer.TOKEN_HASH) {
			p.nextToken() // skip #
		}
		expr := p.parseExpression(PREC_LOWEST)
		if expr != nil {
			fileNums = append(fileNums, expr)
		}
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
		} else {
			break
		}
	}

	return &ast.CloseStatement{BasePos: pos, FileNums: fileNums}
}

func (p *Parser) parseInputStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip INPUT

	// Check for INPUT #n (file input)
	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken() // skip #
		fileNum := p.parseExpression(PREC_LOWEST)
		p.require(lexer.TOKEN_COMMA, "a comma")
		vars := p.parseExpressionList()
		return &ast.FileInputStatement{BasePos: pos, FileNum: fileNum, Variables: vars}
	}

	// Regular INPUT: optional prompt string followed by `;` or `,`
	// e.g.: INPUT "Enter value: ";x  or  INPUT "Enter value: ", x  or  INPUT x
	prompt, noQuestion := "", false
	stay := p.parseStayOnLine()
	if p.curTokenIs(lexer.TOKEN_STRING) {
		prompt = p.curToken.Literal
		p.nextToken() // consume the string literal
		noQuestion = p.curTokenIs(lexer.TOKEN_COMMA)
		if p.curTokenIs(lexer.TOKEN_SEMICOLON) || p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken() // skip prompt separator
		} else if !p.atStatementEnd() {
			p.addError("expected ; or a comma after the text, got %q", p.curToken.Literal)
		}
	}
	vars := p.parseExpressionList()
	return &ast.ReadStatement{BasePos: pos, Variables: vars, IsInput: true, Prompt: prompt, NoQuestion: noQuestion, StayOnLine: stay}
}

// parseStayOnLine skips the semicolon directly after INPUT or LINE INPUT and
// reports whether there is one.
func (p *Parser) parseStayOnLine() bool {
	stay := p.curTokenIs(lexer.TOKEN_SEMICOLON)
	if stay {
		p.nextToken()
	}
	return stay
}

// parseInputCharsArgs parses the arguments of INPUT$(n[, [#]filenum]).
func (p *Parser) parseInputCharsArgs() []ast.Expression {
	args := []ast.Expression{p.parseExpression(PREC_LOWEST)}
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		if p.curTokenIs(lexer.TOKEN_HASH) {
			p.nextToken()
		}
		args = append(args, p.parseExpression(PREC_LOWEST))
	}
	return args
}

func (p *Parser) parseLineStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip LINE

	if p.curTokenIs(lexer.TOKEN_INPUT) {
		p.nextToken() // skip INPUT
		// LINE INPUT [#n,] [prompt;] var$
		if p.curTokenIs(lexer.TOKEN_HASH) {
			p.nextToken()
			fileNum := p.parseExpression(PREC_LOWEST)
			p.require(lexer.TOKEN_COMMA, "a comma")
			vars := p.parseExpressionList()
			return &ast.FileInputStatement{BasePos: pos, FileNum: fileNum, Variables: vars, IsLineInput: true}
		}
		stay := p.parseStayOnLine()
		// Optional prompt string before `;` separator
		prompt := ""
		if p.curTokenIs(lexer.TOKEN_STRING) {
			prompt = p.curToken.Literal
			p.nextToken()
			if p.curTokenIs(lexer.TOKEN_SEMICOLON) || p.curTokenIs(lexer.TOKEN_COMMA) {
				p.nextToken()
			} else if !p.atStatementEnd() {
				p.addError("expected ; or a comma after the text, got %q", p.curToken.Literal)
			}
		}
		vars := p.parseExpressionList()
		return &ast.ReadStatement{BasePos: pos, Variables: vars, IsInput: true, Prompt: prompt, IsLineInput: true, StayOnLine: stay}
	}

	// LINE graphics: LINE [[STEP](x1,y1)]-[STEP](x2,y2) [, color] [, [B[F]] [, style]]
	stmt := &ast.LineStmt{BasePos: pos}
	// Parse coordinate pairs
	if p.curTokenIs(lexer.TOKEN_STEP) {
		stmt.IsStep = true
		p.nextToken()
	}
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		stmt.X1 = p.parseExpression(PREC_LOWEST)
		p.require(lexer.TOKEN_COMMA, "a comma")
		stmt.Y1 = p.parseExpression(PREC_LOWEST)
		p.closeParen()
	}
	ok := false
	if stmt.X2, stmt.Y2, stmt.IsStep2, ok = p.parseSecondPoint(); !ok {
		return nil
	}
	// Optional color
	stmt.Color = p.parseOptionalGraphicsArg()
	// Optional B or BF
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		mode := strings.ToUpper(p.curToken.Literal)
		if mode == "B" || mode == "BF" {
			stmt.BoxMode = mode
			p.nextToken()
		}
		stmt.Style = p.parseOptionalGraphicsArg()
	}

	return stmt
}

// parseSecondPoint parses -[STEP](x, y) of LINE and GET. After an error it skips the
// rest of the line and returns false.
func (p *Parser) parseSecondPoint() (x, y ast.Expression, isStep, ok bool) {
	errs := len(p.errors)
	p.require(lexer.TOKEN_MINUS, "-")
	if len(p.errors) == errs {
		if isStep = p.curTokenIs(lexer.TOKEN_STEP); isStep {
			p.nextToken()
		}
		p.require(lexer.TOKEN_LPAREN, "(")
	}
	if len(p.errors) > errs {
		p.skipToEndOfLine()
		return nil, nil, false, false
	}
	x = p.parseExpression(PREC_LOWEST)
	p.require(lexer.TOKEN_COMMA, "a comma")
	y = p.parseExpression(PREC_LOWEST)
	p.closeParen()
	return x, y, isStep, true
}

func (p *Parser) parseWriteStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip WRITE

	// WRITE #n
	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
		fileNum := p.parseExpression(PREC_LOWEST)
		if !p.atStatementEnd() {
			p.require(lexer.TOKEN_COMMA, "a comma")
		}
		exprs := p.parseWriteList()
		return &ast.FileWriteStatement{BasePos: pos, FileNum: fileNum, Expressions: exprs}
	}

	exprs := p.parseWriteList()
	return &ast.PrintStatement{BasePos: pos, Expressions: exprs, IsWrite: true}
}

// parseWriteList reads the values of WRITE. A semicolon separates them like a comma.
func (p *Parser) parseWriteList() []ast.Expression {
	exprs := p.parseExpressionList()
	for p.curTokenIs(lexer.TOKEN_SEMICOLON) {
		p.nextToken()
		if p.atStatementEnd() {
			p.addError("expected a value after ;")
		}
		exprs = append(exprs, p.parseExpressionList()...)
	}
	return exprs
}

func (p *Parser) parseGetStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip GET

	// Graphics GET: GET [STEP](x1, y1)-[STEP](x2, y2), arrayVar
	// File GET:     GET [#]filenum [, recnum] [, variable]
	isStep := p.curTokenIs(lexer.TOKEN_STEP)
	if isStep {
		p.nextToken()
	}
	if isStep && !p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.addError("expected ( after GET STEP")
		return nil
	}
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		// Graphics GET — parse (x1, y1)-(x2, y2), arrayVar
		p.nextToken() // skip (
		x1 := p.parseExpression(PREC_LOWEST)
		p.require(lexer.TOKEN_COMMA, "a comma")
		y1 := p.parseExpression(PREC_LOWEST)
		p.closeParen()
		x2, y2, isStep2, ok := p.parseSecondPoint()
		if !ok {
			return nil
		}
		var arrayVar ast.Expression
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			arrayVar = p.parseExpression(PREC_LOWEST)
		}
		return &ast.GraphicsGetStatement{BasePos: pos, X1: x1, Y1: y1, X2: x2, Y2: y2, ArrayVar: arrayVar, IsStep: isStep, IsStep2: isStep2}
	}

	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
	}
	fileNum := p.parseExpression(PREC_LOWEST)
	var recOrPos, variable ast.Expression
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		if !p.curTokenIs(lexer.TOKEN_COMMA) && !p.atStatementEnd() {
			recOrPos = p.parseExpression(PREC_LOWEST)
		}
	}
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		variable = p.parseExpression(PREC_LOWEST)
	}
	return &ast.GetStatement{BasePos: pos, FileNum: fileNum, RecordOrPos: recOrPos, Variable: variable}
}

func (p *Parser) parsePutStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip PUT

	// Graphics PUT: PUT [STEP](x, y), arrayVar [, mode]
	// File PUT:     PUT [#]filenum [, recnum] [, variable]
	isStep := p.curTokenIs(lexer.TOKEN_STEP)
	if isStep {
		p.nextToken()
	}
	if isStep && !p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.addError("expected ( after PUT STEP")
		return nil
	}
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		// Graphics PUT — parse (x, y) coordinate pair
		p.nextToken() // skip (
		x := p.parseExpression(PREC_LOWEST)
		p.require(lexer.TOKEN_COMMA, "a comma")
		y := p.parseExpression(PREC_LOWEST)
		p.closeParen()
		var arrayVar ast.Expression
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			arrayVar = p.parseExpression(PREC_LOWEST)
		}
		action := "XOR" // default action verb
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			switch p.curToken.Type {
			case lexer.TOKEN_PSET, lexer.TOKEN_PRESET, lexer.TOKEN_AND, lexer.TOKEN_OR, lexer.TOKEN_XOR:
				action = strings.ToUpper(p.curToken.Literal)
				p.nextToken()
			default:
				// Try to read as identifier
				expr := p.parseExpression(PREC_LOWEST)
				if id, ok := expr.(*ast.Identifier); ok {
					action = strings.ToUpper(id.Name)
				}
			}
		}
		return &ast.GraphicsPutStatement{BasePos: pos, X: x, Y: y, ArrayVar: arrayVar, Action: action, IsStep: isStep}
	}

	// File PUT
	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
	}
	fileNum := p.parseExpression(PREC_LOWEST)
	var recOrPos, variable ast.Expression
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		if !p.curTokenIs(lexer.TOKEN_COMMA) && !p.atStatementEnd() {
			recOrPos = p.parseExpression(PREC_LOWEST)
		}
	}
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		variable = p.parseExpression(PREC_LOWEST)
	}
	return &ast.PutStatement{BasePos: pos, FileNum: fileNum, RecordOrPos: recOrPos, Variable: variable}
}

func (p *Parser) parseSeekStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip SEEK
	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
	}
	fileNum := p.parseExpression(PREC_LOWEST)
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
	}
	position := p.parseExpression(PREC_LOWEST)
	return &ast.SeekStatement{BasePos: pos, FileNum: fileNum, Position: position}
}

func (p *Parser) parseFieldStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip FIELD
	if p.curTokenIs(lexer.TOKEN_HASH) {
		p.nextToken()
	}
	fileNum := p.parseExpression(PREC_LOWEST)
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
	}

	var fields []ast.FieldDef
	for !p.atStatementEnd() {
		length := p.parseExpression(PREC_LOWEST)
		p.require(lexer.TOKEN_AS, "AS")
		varPos := p.curPos()
		varName, target := p.parseStringTarget()
		fields = append(fields, ast.FieldDef{BasePos: varPos, Length: length, VarName: varName, Target: target})
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
		} else {
			break
		}
	}

	return &ast.FieldStatement{BasePos: pos, FileNum: fileNum, Fields: fields}
}

// parseStringTarget parses the variable of FIELD, LSET or RSET: a scalar, an
// array element or a field of a record. The name has no subscripts.
func (p *Parser) parseStringTarget() (name string, target ast.Expression) {
	name = p.curToken.Literal
	target = p.parseIdentifierExpression()
	if _, isCall := target.(*ast.FunctionCall); isCall {
		p.addError("expected a string variable, got function %s", name)
	}
	return name, target
}

func (p *Parser) parseLsetRsetStatement() ast.Statement {
	pos := p.curPos()
	isLset := p.curTokenIs(lexer.TOKEN_LSET)
	p.nextToken() // skip LSET/RSET
	varName, target := p.parseStringTarget()
	if p.curTokenIs(lexer.TOKEN_EQ) {
		p.nextToken()
	}
	value := p.parseExpression(PREC_LOWEST)
	if isLset {
		return &ast.LsetStatement{BasePos: pos, Variable: varName, Target: target, Value: value}
	}
	return &ast.RsetStatement{BasePos: pos, Variable: varName, Target: target, Value: value}
}
