package parser

import (
	"strconv"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/lexer"
)

func (p *Parser) parseSingleExprStatement(keyword string) ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip keyword
	expr := p.parseExpression(PREC_LOWEST)
	switch keyword {
	case "KILL":
		return &ast.KillStatement{BasePos: pos, Filename: expr}
	case "CHDIR":
		return &ast.ChdirStatement{BasePos: pos, Path: expr}
	case "MKDIR":
		return &ast.MkdirStatement{BasePos: pos, Path: expr}
	case "RMDIR":
		return &ast.RmdirStatement{BasePos: pos, Path: expr}
	}
	return nil
}

func (p *Parser) parseNameStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip NAME
	oldName := p.parseExpression(PREC_LOWEST)
	p.require(lexer.TOKEN_AS, "AS")
	newName := p.parseExpression(PREC_LOWEST)
	return &ast.NameStatement{BasePos: pos, OldName: oldName, NewName: newName}
}

func (p *Parser) parseDelayStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip DELAY
	return &ast.DelayStatement{BasePos: pos, Seconds: p.parseExpression(PREC_LOWEST)}
}

// parseSleepStatement parses SLEEP [seconds].
func (p *Parser) parseSleepStatement() ast.Statement {
	stmt := &ast.DelayStatement{BasePos: p.curPos(), IsSleep: true}
	p.nextToken() // skip SLEEP
	if !p.atStatementEnd() {
		stmt.Seconds = p.parseExpression(PREC_LOWEST)
	}
	return stmt
}

// parseOptionalArgs parses up to limit arguments separated by commas. An
// argument that was left out, as in LOCATE , 5, is nil. The result always has
// limit elements.
func (p *Parser) parseOptionalArgs(limit int) []ast.Expression {
	args := make([]ast.Expression, limit)
	for i := range args {
		if !p.curTokenIs(lexer.TOKEN_COMMA) && !p.atStatementEnd() {
			args[i] = p.parseExpression(PREC_LOWEST)
		}
		if i == limit-1 || !p.curTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}
	return args
}

func (p *Parser) parseViewStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip VIEW
	stmt := &ast.ViewStatement{BasePos: pos}
	if p.curTokenIs(lexer.TOKEN_PRINT) {
		stmt.IsPrint = true
		p.nextToken()
		if !p.atStatementEnd() {
			stmt.Top = p.parseExpression(PREC_LOWEST)
			if p.curTokenIs(lexer.TOKEN_TO) {
				p.nextToken()
				stmt.Bottom = p.parseExpression(PREC_LOWEST)
			}
		}
		return stmt
	}
	if p.atStatementEnd() {
		return stmt // plain VIEW
	}
	// VIEW [SCREEN] (x1,y1)-(x2,y2) [, [fill] [, border]]
	if p.curTokenIs(lexer.TOKEN_SCREEN) {
		stmt.IsScreen = true
		p.nextToken()
	}
	var ok bool
	if stmt.X1, stmt.Y1, stmt.X2, stmt.Y2, ok = p.parseCorners("VIEW"); !ok {
		return nil
	}
	stmt.FillColor = p.parseOptionalGraphicsArg()
	stmt.BorderColor = p.parseOptionalGraphicsArg()
	return stmt
}

// parseOptionalGraphicsArg parses ", expr". It returns nil when there is no
// comma, or when the argument after the comma is left out.
func (p *Parser) parseOptionalGraphicsArg() ast.Expression {
	if !p.curTokenIs(lexer.TOKEN_COMMA) {
		return nil
	}
	p.nextToken()
	if p.curTokenIs(lexer.TOKEN_COMMA) || p.atStatementEnd() {
		return nil
	}
	return p.parseExpression(PREC_LOWEST)
}

// parseCorners parses "(x1,y1)-(x2,y2)" of VIEW and WINDOW. When a part is
// missing it records an error, skips the statement and returns ok = false.
func (p *Parser) parseCorners(keyword string) (x1, y1, x2, y2 ast.Expression, ok bool) {
	expect := func(t lexer.TokenType, text string) bool {
		if !p.curTokenIs(t) {
			p.addError("expected %s in %s (x1,y1)-(x2,y2)", text, keyword)
			p.skipToEndOfLine()
			return false
		}
		p.nextToken()
		return true
	}
	point := func() (x, y ast.Expression, ok bool) {
		if !expect(lexer.TOKEN_LPAREN, "(") {
			return nil, nil, false
		}
		x = p.parseExpression(PREC_LOWEST)
		if !expect(lexer.TOKEN_COMMA, ",") {
			return nil, nil, false
		}
		y = p.parseExpression(PREC_LOWEST)
		return x, y, expect(lexer.TOKEN_RPAREN, ")")
	}
	if x1, y1, ok = point(); !ok || !expect(lexer.TOKEN_MINUS, "-") {
		return nil, nil, nil, nil, false
	}
	x2, y2, ok = point()
	return x1, y1, x2, y2, ok
}

func (p *Parser) parseWindowStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip WINDOW
	stmt := &ast.WindowStatement{BasePos: pos}
	if p.atStatementEnd() {
		return stmt // plain WINDOW
	}
	if p.curTokenIs(lexer.TOKEN_SCREEN) {
		stmt.IsScreen = true
		p.nextToken()
	}
	var ok bool
	if stmt.X1, stmt.Y1, stmt.X2, stmt.Y2, ok = p.parseCorners("WINDOW"); !ok {
		return nil
	}
	return stmt
}

func (p *Parser) parsePaletteStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip PALETTE
	// PALETTE with no args restores the default palette.
	if p.atStatementEnd() {
		return &ast.PaletteStatement{BasePos: pos}
	}
	if p.curTokenIs(lexer.TOKEN_USING) {
		p.nextToken()
		if p.atStatementEnd() {
			p.addError("expected an array after PALETTE USING")
			return nil
		}
		return &ast.PaletteStatement{BasePos: pos, Array: p.parseExpression(PREC_LOWEST)}
	}
	// PALETTE index, color
	index := p.parseExpression(PREC_LOWEST)
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
	}
	color := p.parseExpression(PREC_LOWEST)
	return &ast.PaletteStatement{BasePos: pos, Index: index, Color: color}
}

// parseIdentifierStatement handles bare identifiers (assignments or sub-calls).
//
// When parseStatement() sees TOKEN_IDENTIFIER or TOKEN_INTEGER it cannot
// immediately know what construct it is looking at. It delegates here to
// disambiguate:
//
//	Integer token     → line number statement (old-style BASIC line numbering)
//	WRITE# / GET$ / PUT$ → special file I/O forms fused with a suffix token
//	identifier = expr → assignment (handled by parseAssignment)
//	identifier args   → implicit sub-call without CALL keyword (same as CALL)
//
// The file I/O special cases (WRITE#, GET$, PUT$) arise because the lexer
// attaches the '#' or '$' character to the keyword as a type suffix, producing
// a single TOKEN_IDENTIFIER with a compound literal. Catching these here avoids
// adding more token types to the main parseStatement dispatch.
func (p *Parser) parseIdentifierStatement() ast.Statement {
	pos := p.curPos()

	// Check if this is a line number
	if p.curTokenIs(lexer.TOKEN_INTEGER) {
		num, _ := strconv.Atoi(p.curToken.Literal)
		p.nextToken()
		return &ast.LineNumberStatement{BasePos: pos, Number: num}
	}

	// Handle identifiers that are tokenized with type-suffix characters but
	// are actually special statement keywords.
	upper := strings.ToUpper(p.curToken.Literal)
	switch upper {
	case "WRITE#":
		// WRITE# n, expr, ... — file write (lexer fuses WRITE and # into WRITE#)
		p.nextToken() // skip WRITE#
		fileNum := p.parseExpression(PREC_LOWEST)
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
		}
		exprs := p.parseExpressionList()
		return &ast.FileWriteStatement{BasePos: pos, FileNum: fileNum, Expressions: exprs}
	case "PUT$":
		// PUT$ [#]filenum, data$ — binary file put
		p.nextToken()
		if p.curTokenIs(lexer.TOKEN_HASH) {
			p.nextToken()
		}
		fileNum := p.parseExpression(PREC_LOWEST)
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
		}
		data := p.parseExpression(PREC_LOWEST)
		return &ast.FilePrintStatement{BasePos: pos, FileNum: fileNum, Expressions: []ast.Expression{data}, IsBinaryPut: true}
	case "GET$":
		// GET$ [#]filenum, length, var$ — binary file get
		p.nextToken()
		if p.curTokenIs(lexer.TOKEN_HASH) {
			p.nextToken()
		}
		fileNum := p.parseExpression(PREC_LOWEST)
		var args []ast.Expression
		for p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			args = append(args, p.parseExpression(PREC_LOWEST))
		}
		return &ast.FileInputStatement{BasePos: pos, FileNum: fileNum, Variables: args, IsBinaryGet: true}
	case "DELAY":
		// As SLEEP, it can be the name of a variable.
		if !p.peekTokenIs(lexer.TOKEN_EQ) && !p.ownNames["DELAY"] {
			return p.parseDelayStatement()
		}
	case "SLEEP":
		// A variable may be named SLEEP: it is not a reserved word in Turbo BASIC.
		if !p.peekTokenIs(lexer.TOKEN_EQ) {
			return p.parseSleepStatement()
		}
	}

	// Identifier — could be assignment or sub call
	if p.peekTokenIs(lexer.TOKEN_LPAREN) || canStartExpression(p.peekToken.Type) || isStatementEnd(p.peekToken.Type) {
		return p.parseImplicitCall(pos)
	}
	return p.parseAssignment(pos)
}

// parseImplicitCall parses a SUB call without CALL: "S", "S 2", "S (2), x$".
//
// "S (2), 3" and "A(2) = 3" start with the same tokens, so for a name followed
// by a parenthesis the choice is made after the closing parenthesis, and an
// array assignment is parsed here too.
func (p *Parser) parseImplicitCall(pos ast.Position) ast.Statement {
	name := p.curToken.Literal
	var args []ast.Expression

	if p.peekTokenIs(lexer.TOKEN_LPAREN) {
		target := p.parseIdentifierExpression()
		var inner []ast.Expression
		switch t := target.(type) {
		case *ast.ArrayAccess:
			inner = t.Indices
		case *ast.FunctionCall:
			inner = t.Args
		}
		if p.curTokenIs(lexer.TOKEN_EQ) || len(inner) != 1 || inner[0] == nil {
			return p.parseAssignmentTo(pos, target)
		}
		// The parentheses belong to the first argument, which can go on after
		// them: S (A + B) * 2, C
		group := &ast.GroupExpr{BasePos: inner[0].Pos(), Inner: inner[0]}
		args = append(args, p.parseInfixTail(group, PREC_LOWEST))
		if p.curTokenIs(lexer.TOKEN_COMMA) {
			p.nextToken()
			args = append(args, p.parseExpressionList()...)
		}
	} else {
		p.nextToken() // skip name
		args = p.parseExpressionList()
	}

	if !p.atStatementEnd() {
		p.addError("expected end of statement after the arguments of %s, got %s", name, lexer.TokenName(p.curToken.Type))
		p.skipToEndOfLine()
	}
	return newCall(pos, name, args)
}

// newCall builds the node for a SUB call: an assignment of a FunctionCall to
// its own name, with all three nodes at the same position.
func newCall(pos ast.Position, name string, args []ast.Expression) ast.Statement {
	return &ast.LetStatement{
		BasePos: pos,
		Name:    &ast.Identifier{BasePos: pos, Name: name},
		Value:   &ast.FunctionCall{BasePos: pos, Name: name, Args: args},
	}
}

// isEndBlock returns true if the current END token is a block-closing keyword
// (END IF, END SELECT, END SUB, END FUNCTION, END DEF, END TYPE).
// A bare END on its own line is a program-termination statement, not a block closer.
//
// # Tutorial note — why END is ambiguous
//
// "END" in BASIC has two completely different meanings:
//
//  1. Program terminator:   END          (stops the program, like os.Exit)
//  2. Block closer:         END IF       (closes an IF block)
//     END SUB      (closes a SUB declaration)
//     END FUNCTION (closes a FUNCTION declaration)
//     … and so on
//
// The parser must look one token ahead (peekToken) to tell the two cases apart.
// isEndBlock() encapsulates this lookahead so that parseBlockUntil() can call
// it in one place rather than repeating the switch everywhere.
//
// This is an example of a context-sensitive grammar rule where the same token
// ("END") has different structural meanings depending on what follows it.
// A strictly context-free grammar cannot express this without an epsilon rule
// and a costly reorganisation; a recursive-descent parser handles it cleanly
// with a single lookahead check.
func (p *Parser) isEndBlock() bool {
	next := p.peekToken
	return next.Type == lexer.TOKEN_IF ||
		next.Type == lexer.TOKEN_SELECT ||
		next.Type == lexer.TOKEN_SUB ||
		next.Type == lexer.TOKEN_FUNCTION ||
		next.Type == lexer.TOKEN_DEF ||
		next.Type == lexer.TOKEN_TYPE
}

// parseBlockUntil parses statements until one of the terminating tokens is found.
//
// This is the compiler's "read a block of code" workhorse. It is called by
// every block-structured construct — IF, FOR, WHILE, DO, SUB, FUNCTION, DEF —
// and in each case the caller passes the specific token(s) that mark the end
// of that block:
//
//	parseBlockUntil(TOKEN_NEXT)          → reads the body of a FOR loop
//	parseBlockUntil(TOKEN_WEND)          → reads the body of a WHILE loop
//	parseBlockUntil(TOKEN_END)           → reads the body of a SUB or FUNCTION
//	parseBlockUntil(TOKEN_ELSE, TOKEN_ELSEIF, TOKEN_END) → reads an IF branch
//
// The variadic terminators ...TokenType design allows different constructs to
// share a single generic block reader without creating separate specialised
// functions for each loop type.
//
// Special care is taken for TOKEN_END because "END" can appear both as a
// block terminator (END SUB) and as a program-end statement. The isEndBlock()
// lookahead check resolves this ambiguity.
func (p *Parser) parseBlockUntil(terminators ...lexer.TokenType) []ast.Statement {
	var stmts []ast.Statement

	for {
		if p.pendingNext > 0 {
			// A NEXT list in the last statement also closes the loop that
			// this block belongs to.
			for _, t := range terminators {
				if t == lexer.TOKEN_NEXT {
					return stmts
				}
			}
			p.rejectPendingNext()
		}

		if p.curToken.Type == lexer.TOKEN_EOF {
			break
		}

		// Check for terminators.
		// Special case: TOKEN_END is only a block terminator if followed by
		// a block-closing keyword (IF, SELECT, SUB, FUNCTION, DEF).
		// A bare END (program-end statement) should be parsed normally.
		for _, t := range terminators {
			if p.curToken.Type == t {
				if t == lexer.TOKEN_END && len(p.openBlocks) > 0 {
					break // checked below
				}
				if t == lexer.TOKEN_END && !p.isEndBlock() {
					break // Not a block closer — fall through to parseStatement
				}
				return stmts
			}
		}
		// The end of this block, or of an outer one when this block has no end.
		if p.atOpenBlockEnd() {
			return stmts
		}

		if p.curToken.Type == lexer.TOKEN_EOL || p.curToken.Type == lexer.TOKEN_COLON {
			p.nextToken()
			continue
		}

		if p.curToken.Type == lexer.TOKEN_COLON {
			p.nextToken()
			continue
		}

		stmt := p.parseWholeStatement()
		if stmt != nil {
			stmts = append(stmts, stmt)
		}
	}

	return stmts
}

// parseIdentifierAsIdent parses the current token as a simple Identifier.
func (p *Parser) parseIdentifierAsIdent() *ast.Identifier {
	pos := p.curPos()
	name := p.curToken.Literal
	typeSuffix := ""
	if len(name) > 0 {
		last := name[len(name)-1]
		if last == '%' || last == '&' || last == '!' || last == '#' || last == '$' {
			typeSuffix = string(last)
			name = name[:len(name)-1]
		}
	}
	p.nextToken()
	return &ast.Identifier{BasePos: pos, Name: name, TypeSuffix: typeSuffix}
}

// parseTypeBlock parses a TYPE name ... END TYPE user-defined type declaration.
// Fields have the form: fieldname AS typename
func (p *Parser) parseTypeBlock() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip TYPE
	name := p.curToken.Literal
	p.nextToken()
	p.expectStatementEnd(len(p.errors))

	var fields []ast.TypeField
	for {
		if p.curTokenIs(lexer.TOKEN_EOF) {
			p.addErrorAt(pos, "TYPE without END TYPE")
			break
		}
		// A line number before a field or END TYPE has no meaning.
		if p.atStatementEnd() || p.curTokenIs(lexer.TOKEN_INTEGER) {
			p.nextToken()
			continue
		}
		if p.curIsMeta() {
			p.parseMeta()
			continue
		}
		if p.curTokenIs(lexer.TOKEN_END) {
			if !p.peekTokenIs(lexer.TOKEN_TYPE) {
				p.addErrorAt(pos, "TYPE without END TYPE")
				break
			}
			p.nextToken() // skip END
			p.nextToken() // skip TYPE
			break
		}
		errs := len(p.errors)
		fieldPos := p.curPos()
		p.requireName("a field")
		if strings.TrimRight(p.curToken.Literal, typeSuffixes) != p.curToken.Literal {
			p.addError("the name of a field cannot have a type suffix")
		}
		fieldName := p.spell(p.curToken.Literal) // a keyword is a valid field name
		p.nextToken()
		typeName := ""
		var length ast.Expression
		if p.curTokenIs(lexer.TOKEN_AS) {
			p.nextToken() // skip AS
			typeName = strings.ToUpper(p.curToken.Literal)
			p.nextToken()
			if p.curTokenIs(lexer.TOKEN_STAR) && typeName == "STRING" {
				p.nextToken() // skip *
				length = p.parseExpression(PREC_LOWEST)
			}
			p.expectStatementEnd(errs)
		} else if len(p.errors) == errs {
			p.addError("expected AS after the field name, got %s (%q)", lexer.TokenName(p.curToken.Type), p.curToken.Literal)
		}
		if fieldName != "" {
			fields = append(fields, ast.TypeField{BasePos: fieldPos, Name: fieldName, TypeName: typeName, Length: length})
		}
		p.skipToEndOfLine()
	}
	return &ast.TypeBlockStatement{BasePos: pos, Name: name, Fields: fields}
}

// parseFnName parses "FN name" and returns the name that the form without the
// space has, FNname, and its type suffix. The two forms name the same function.
func (p *Parser) parseFnName() (name, suffix string) {
	p.nextToken() // skip FN
	lit := "FN" + p.curToken.Literal
	name = strings.TrimRight(lit, "%&!#$")
	suffix = lit[len(name):]
	// Use the spelling of the first use, as nextToken does.
	key := strings.ToUpper(name)
	if first, ok := p.spelling[key]; ok {
		name = first
	} else {
		p.spelling[key] = name
	}
	p.nextToken() // skip name
	return name, suffix
}

// parseFnAssign parses FN name = expr (return value assignment inside a DEF FN block)
// or FN name(args) as a standalone call (discard return value).
func (p *Parser) parseFnAssign() ast.Statement {
	pos := p.curPos()
	name, suffix := p.parseFnName()
	if p.curTokenIs(lexer.TOKEN_EQ) {
		p.nextToken() // skip =
		val := p.parseExpression(PREC_LOWEST)
		return &ast.FnAssignStatement{BasePos: pos, Name: name[len("FN"):], Value: val}
	}
	// FN name(args) as a standalone call — use LetStatement with a dummy target
	var args []ast.Expression
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		args = p.parseExpressionList()
		p.closeParen()
	}
	call := &ast.FunctionCall{BasePos: pos, Name: name + suffix, Args: args}
	return &ast.LetStatement{
		BasePos: pos,
		Name:    &ast.Identifier{BasePos: pos, Name: "_fn_" + name[len("FN"):], TypeSuffix: suffix},
		Value:   call,
	}
}

// parseFnCallExpression parses FN name(args) in an expression context. The
// result is the same as for FNname(args).
func (p *Parser) parseFnCallExpression() ast.Expression {
	pos := p.curPos()
	name, suffix := p.parseFnName()
	if !p.curTokenIs(lexer.TOKEN_LPAREN) {
		return &ast.Identifier{BasePos: pos, Name: name, TypeSuffix: suffix}
	}
	p.nextToken() // skip (
	args := p.parseExpressionList()
	p.closeParen()
	return &ast.FunctionCall{BasePos: pos, Name: name + suffix, Args: args}
}

// parsePokeStatement parses POKE address, value.
func (p *Parser) parsePokeStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip POKE
	addr := p.parseExpression(PREC_LOWEST)
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
	}
	val := p.parseExpression(PREC_LOWEST)
	return &ast.PokeStatement{BasePos: pos, Address: addr, Value: val}
}

func (p *Parser) parseClsStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip CLS
	var mode ast.Expression
	switch p.curToken.Type {
	case lexer.TOKEN_INTEGER, lexer.TOKEN_SINGLE, lexer.TOKEN_DOUBLE, lexer.TOKEN_IDENTIFIER, lexer.TOKEN_LPAREN, lexer.TOKEN_MINUS:
		mode = p.parseExpression(PREC_LOWEST)
	}
	return &ast.ClsStatement{BasePos: pos, Mode: mode}
}

func (p *Parser) parseLocateStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip LOCATE
	// row, col, cursor, start, stop: the last two are the shape of the cursor, which is ignored.
	args := p.parseOptionalArgs(5)
	return &ast.LocateStatement{BasePos: pos, Row: args[0], Col: args[1], Cursor: args[2]}
}

func (p *Parser) parseColorStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip COLOR
	args := p.parseOptionalArgs(3)
	return &ast.ColorStatement{BasePos: pos, Foreground: args[0], Background: args[1], Border: args[2]}
}

func (p *Parser) parseSoundStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip SOUND
	freq := p.parseExpression(PREC_LOWEST)
	if !p.curTokenIs(lexer.TOKEN_COMMA) {
		p.addError("expected comma in SOUND")
	} else {
		p.nextToken()
	}
	dur := p.parseExpression(PREC_LOWEST)
	return &ast.SoundStatement{BasePos: pos, Frequency: freq, Duration: dur}
}

func (p *Parser) parsePlayDrawStatement(keyword string) ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip PLAY/DRAW
	cmdStr := p.parseExpression(PREC_LOWEST)
	if keyword == "PLAY" {
		return &ast.PlayStatement{BasePos: pos, CommandString: cmdStr}
	}
	return &ast.DrawStmt{BasePos: pos, CommandString: cmdStr}
}

func (p *Parser) parseScreenStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip SCREEN
	args := p.parseOptionalArgs(4)
	return &ast.ScreenStatement{BasePos: pos, Mode: args[0], ColorSwitch: args[1], ActivePage: args[2], VisualPage: args[3]}
}

func (p *Parser) parseOptionStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip OPTION
	if p.curTokenIs(lexer.TOKEN_BASE) {
		p.nextToken() // skip BASE
		val, _ := strconv.Atoi(p.curToken.Literal)
		if !p.curTokenIs(lexer.TOKEN_INTEGER) || val > 1 {
			p.addError("OPTION BASE must be 0 or 1")
			p.skipToEndOfLine()
			return nil
		}
		p.nextToken()
		return &ast.OptionBaseStatement{BasePos: pos, Value: val}
	}
	p.addError("expected BASE after OPTION")
	p.skipToEndOfLine()
	return nil
}

func (p *Parser) parseDefTypeStatement() ast.Statement {
	pos := p.curPos()
	typeName := strings.ToUpper(p.curToken.Literal)
	p.nextToken()

	var ranges []ast.LetterRange
	for {
		start, ok := p.parseDefLetter(typeName)
		end := start
		if ok && p.curTokenIs(lexer.TOKEN_MINUS) {
			p.nextToken()
			end, ok = p.parseDefLetter(typeName)
		}
		if !ok {
			p.skipToEndOfLine()
			return nil
		}
		ranges = append(ranges, ast.LetterRange{Start: start, End: end})
		if !p.curTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}

	return &ast.DefTypeStatement{BasePos: pos, LetterRanges: ranges, Type: typeName}
}

// parseDefLetter reads one letter of DEFINT and the like.
func (p *Parser) parseDefLetter(keyword string) (letter byte, ok bool) {
	if !p.curTokenIs(lexer.TOKEN_IDENTIFIER) || len(p.curToken.Literal) != 1 {
		p.addError("expected a letter in %s, got %s", keyword, lexer.TokenName(p.curToken.Type))
		return 0, false
	}
	letter = strings.ToUpper(p.curToken.Literal)[0]
	p.nextToken()
	return letter, true
}

func (p *Parser) parseScopeStatement() ast.Statement {
	pos := p.curPos()
	modifier := strings.ToUpper(p.curToken.Literal)
	p.nextToken()

	isShared := false
	if modifier == "COMMON" && p.curTokenIs(lexer.TOKEN_SHARED) {
		isShared = true
		p.nextToken()
	}
	if modifier == "COMMON" && p.curTokenIs(lexer.TOKEN_SLASH) {
		// COMMON /NAME/ A: the name of the block matters only with CHAIN.
		p.nextToken() // skip /
		if p.curTokenIs(lexer.TOKEN_IDENTIFIER) {
			p.nextToken()
		}
		if !p.curTokenIs(lexer.TOKEN_SLASH) {
			p.addError("expected / after the block name of COMMON, got %s", lexer.TokenName(p.curToken.Type))
			p.skipToEndOfLine()
			return nil
		}
		p.nextToken()
	}

	var vars []string
	var isArray []bool
	var decls []ast.DimDecl
	for {
		decl := p.parseDeclName()
		// Empty parentheses mark an array: SHARED A(). Only STATIC creates the
		// array, STATIC A(5), so only STATIC has bounds.
		array := p.curTokenIs(lexer.TOKEN_LPAREN) && p.peekTokenIs(lexer.TOKEN_RPAREN)
		if array {
			p.nextToken()
			p.nextToken()
		} else if modifier == "STATIC" {
			p.parseBounds(&decl)
			array = len(decl.Dimensions) > 0
		}
		p.parseAsType(&decl)
		name := decl.Name + decl.TypeSuffix
		if modifier == "SHARED" && decl.ElementType == "" {
			p.shareRecord(name)
		} else {
			p.declareRecord(name, decl.ElementType, array)
		}
		vars = append(vars, name)
		isArray = append(isArray, array)
		decls = append(decls, decl)
		if !p.curTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}

	return &ast.ScopeStatement{BasePos: pos, Modifier: modifier, Variables: vars, IsArray: isArray, IsShared: isShared, Decls: decls}
}

func (p *Parser) parseCallStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip CALL

	p.requireName("the SUB")
	name := p.curToken.Literal
	p.nextToken()

	var args []ast.Expression
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
		args = p.parseExpressionList()
		p.closeParen()
	}

	return newCall(pos, name, args)
}

func (p *Parser) parseRandomizeStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip RANDOMIZE
	var seed ast.Expression
	if !p.atStatementEnd() {
		seed = p.parseExpression(PREC_LOWEST)
	}
	return &ast.RandomizeStatement{
		BasePos: pos,
		Seed:    seed,
	}
}

func (p *Parser) parsePsetStatement() ast.Statement {
	pos := p.curPos()
	isPreset := p.curTokenIs(lexer.TOKEN_PRESET)
	p.nextToken() // skip PSET/PRESET

	isStep := false
	if p.curTokenIs(lexer.TOKEN_STEP) {
		isStep = true
		p.nextToken()
	}

	if !p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.addError("expected ( after PSET/PRESET")
		return nil
	}
	p.nextToken()
	x := p.parseExpression(PREC_LOWEST)
	p.require(lexer.TOKEN_COMMA, "a comma")
	y := p.parseExpression(PREC_LOWEST)
	p.closeParen()

	color := p.parseOptionalGraphicsArg()

	return &ast.PsetStatement{BasePos: pos, X: x, Y: y, Color: color, IsStep: isStep, IsPreset: isPreset}
}

func (p *Parser) parseCircleStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip CIRCLE

	isStep := p.curTokenIs(lexer.TOKEN_STEP)
	if isStep {
		p.nextToken()
	}
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
	}
	x := p.parseExpression(PREC_LOWEST)
	p.require(lexer.TOKEN_COMMA, "a comma")
	y := p.parseExpression(PREC_LOWEST)
	p.closeParen()

	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
	}
	radius := p.parseExpression(PREC_LOWEST)

	color := p.parseOptionalGraphicsArg()
	start := p.parseOptionalGraphicsArg()
	end := p.parseOptionalGraphicsArg()
	aspect := p.parseOptionalGraphicsArg()

	return &ast.CircleStmt{BasePos: pos, X: x, Y: y, Radius: radius, Color: color, Start: start, End: end, Aspect: aspect, IsStep: isStep}
}

func (p *Parser) parsePaintStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip PAINT
	isStep := p.curTokenIs(lexer.TOKEN_STEP)
	if isStep {
		p.nextToken()
	}
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken()
	}
	x := p.parseExpression(PREC_LOWEST)
	p.require(lexer.TOKEN_COMMA, "a comma")
	y := p.parseExpression(PREC_LOWEST)
	p.closeParen()
	fill := p.parseOptionalGraphicsArg()
	border := p.parseOptionalGraphicsArg()
	return &ast.PaintStmt{BasePos: pos, X: x, Y: y, FillColor: fill, BorderColor: border, IsStep: isStep}
}
