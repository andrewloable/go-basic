package parser

import (
	"errors"
	"strconv"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/lexer"
)

// parseDimStatement handles DIM (declare) and REDIM (re-dimension) statements.
//
// DIM allocates memory for variables and arrays. Without DIM, BASIC creates
// variables implicitly on first use. With DIM the programmer can:
//
//  1. Declare the type of a scalar variable:  DIM x AS DOUBLE
//  2. Allocate a fixed-size array:            DIM arr(10) AS INTEGER
//  3. Declare a multi-dimensional array:      DIM grid(5, 5)
//  4. Specify lower and upper bounds:         DIM a(1 TO 10)
//
// REDIM is DIM's runtime variant: it can change array dimensions after
// the initial allocation, which is useful for dynamic data structures.
//
// The isRedim parameter distinguishes the two so the caller can pass the
// right keyword token type; both are otherwise parsed identically.
func (p *Parser) parseDimStatement(isRedim bool) ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip DIM/REDIM

	// Check for optional scope modifiers: SHARED, LOCAL, STATIC, COMMON, DYNAMIC
	isShared, isDynamic := false, p.dynamic
	var modifiers []lexer.Token
	for p.curTokenIs(lexer.TOKEN_SHARED) || p.curTokenIs(lexer.TOKEN_LOCAL) ||
		p.curTokenIs(lexer.TOKEN_STATIC) || p.curTokenIs(lexer.TOKEN_COMMON) ||
		(p.curTokenIs(lexer.TOKEN_IDENTIFIER) && strings.ToUpper(p.curToken.Literal) == "DYNAMIC") {
		if p.curTokenIs(lexer.TOKEN_SHARED) {
			isShared = true
		} else if p.curTokenIs(lexer.TOKEN_STATIC) {
			isDynamic = false
		} else if p.curTokenIs(lexer.TOKEN_IDENTIFIER) {
			isDynamic = true
		}
		modifiers = append(modifiers, p.curToken)
		p.nextToken()
	}

	if !isRedim && p.atOpenArray() {
		return p.parseOpenArrays(pos, isShared, modifiers)
	}

	var decls []ast.DimDecl

	for {
		decl := p.parseDimDecl()
		decl.IsDynamic = isDynamic
		decls = append(decls, decl)
		if !p.curTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		if !isRedim && p.openArrayFollows() {
			p.splitDim(modifiers)
			break
		}
		p.nextToken() // skip comma
	}

	if isRedim {
		return &ast.RedimStatement{BasePos: pos, Declarations: decls, IsShared: isShared}
	}
	return &ast.DimStatement{BasePos: pos, Declarations: decls, IsShared: isShared}
}

// parseOpenArrays parses the names with empty parentheses at the start of the
// list of DIM: DIM SHARED A() AS INTEGER declares an array that a later REDIM
// creates. COMMON does the same, and so does LOCAL in a procedure.
func (p *Parser) parseOpenArrays(pos ast.Position, isShared bool, modifiers []lexer.Token) ast.Statement {
	stmt := &ast.ScopeStatement{BasePos: pos, Modifier: "COMMON", IsShared: isShared}
	if p.recs.proc != nil {
		stmt.Modifier = "LOCAL"
	}
	for {
		decl := p.parseDeclName()
		p.nextToken() // skip (
		p.nextToken() // skip )
		p.parseAsType(&decl)
		stmt.Variables = append(stmt.Variables, decl.Name+decl.TypeSuffix)
		stmt.IsArray = append(stmt.IsArray, true)
		stmt.Decls = append(stmt.Decls, decl)
		if !p.curTokenIs(lexer.TOKEN_COMMA) {
			return stmt
		}
		if !p.openArrayFollows() {
			p.splitDim(modifiers)
			return stmt
		}
		p.nextToken() // skip comma
	}
}

// atOpenArray reports whether the current token starts "A()".
func (p *Parser) atOpenArray() bool {
	if len(p.injected) > 0 {
		return p.peekTokenIs(lexer.TOKEN_LPAREN) && p.injected[0].Type == lexer.TOKEN_RPAREN
	}
	return p.peekTokenIs(lexer.TOKEN_LPAREN) && p.following(0).Type == lexer.TOKEN_RPAREN
}

// openArrayFollows reports whether "A()" follows the current token.
func (p *Parser) openArrayFollows() bool {
	return len(p.injected) == 0 && p.following(0).Type == lexer.TOKEN_LPAREN && p.following(1).Type == lexer.TOKEN_RPAREN
}

// splitDim turns the comma at the current token into ": DIM", with the same
// modifiers.
func (p *Parser) splitDim(modifiers []lexer.Token) {
	next := p.peekToken
	next.Literal = p.peekRaw
	p.injected = append(append(append([]lexer.Token{}, modifiers...), next), p.injected...)
	p.curToken.Type = lexer.TOKEN_COLON
	p.peekToken = lexer.Token{Type: lexer.TOKEN_DIM, Literal: "DIM", Line: next.Line, Column: next.Column}
}

func (p *Parser) parseDimDecl() ast.DimDecl {
	decl := p.parseDeclName()
	p.parseBounds(&decl)
	p.parseAsType(&decl)
	p.declareRecord(decl.Name+decl.TypeSuffix, decl.ElementType, len(decl.Dimensions) > 0)
	return decl
}

// parseDeclName parses the name of a variable in a declaration.
func (p *Parser) parseDeclName() ast.DimDecl {
	decl := ast.DimDecl{BasePos: p.curPos()}
	p.requireName("a variable")

	name := p.curToken.Literal
	// Split type suffix
	if len(name) > 0 {
		last := name[len(name)-1]
		if last == '%' || last == '&' || last == '!' || last == '#' || last == '$' {
			decl.TypeSuffix = string(last)
			name = name[:len(name)-1]
		}
	}
	decl.Name = name
	p.nextToken()
	return decl
}

// parseBounds parses the bounds of an array, if there are any.
func (p *Parser) parseBounds(decl *ast.DimDecl) {
	if p.curTokenIs(lexer.TOKEN_LPAREN) {
		p.nextToken() // skip (
		for {
			dimRange := ast.DimRange{BasePos: p.curPos()}
			first := p.parseExpression(PREC_LOWEST)
			if p.curTokenIs(lexer.TOKEN_TO) {
				p.nextToken() // skip TO
				dimRange.Lower = first
				dimRange.Upper = p.parseExpression(PREC_LOWEST)
			} else {
				dimRange.Upper = first
			}
			decl.Dimensions = append(decl.Dimensions, dimRange)
			if !p.curTokenIs(lexer.TOKEN_COMMA) {
				break
			}
			p.nextToken()
		}
		p.closeParen()
	}
}

// parseAsType parses the AS clause of a declaration, if there is one.
func (p *Parser) parseAsType(decl *ast.DimDecl) {
	if p.curTokenIs(lexer.TOKEN_AS) {
		p.nextToken() // skip AS
		if p.curTokenIs(lexer.TOKEN_STRING_KW) {
			decl.ElementType = "STRING"
			p.nextToken()
			if p.curTokenIs(lexer.TOKEN_STAR) {
				p.nextToken() // skip *
				decl.StringLength = p.parseExpression(PREC_LOWEST)
			}
		} else {
			p.requireName("a type")
			decl.ElementType = strings.ToUpper(p.curToken.Literal)
			p.nextToken()
		}
		p.checkSuffix(decl.BasePos, decl.Name+decl.TypeSuffix, decl.ElementType)
	}
}

// checkSuffix reports a name with a type suffix that has another type after AS.
func (p *Parser) checkSuffix(pos ast.Position, name, typ string) {
	if name == "" {
		return
	}
	of := map[byte]string{'%': "INTEGER", '&': "LONG", '!': "SINGLE", '#': "DOUBLE", '$': "STRING"}
	if want := of[name[len(name)-1]]; want != "" && typ != want {
		p.addErrorAt(pos, "%s is %s because of its suffix, not %s", name, want, typ)
	}
}

// parseSubDeclaration parses SUB name(params) … END SUB.
//
// SUBs are the primary code-organisation mechanism in Turbo BASIC. Unlike
// functions, they do not return a value and are called as statements (not
// inside expressions).
//
// The parsing strategy mirrors the general recursive-descent pattern:
//  1. Consume the SUB keyword and read the name.
//  2. Parse the parameter list (delegated to parseParameterList).
//  3. Call parseBlockUntil(TOKEN_END) to collect all body statements.
//     The sentinel is TOKEN_END; parseBlockUntil knows to stop only when
//     TOKEN_END is followed by TOKEN_SUB (via isEndBlock()), distinguishing
//     "END SUB" from a bare "END" program-terminator.
//  4. Consume "END SUB".
func (p *Parser) parseSubDeclaration() ast.Statement {
	pos := p.curPos()
	errs := len(p.errors)
	p.nextToken() // skip SUB
	p.rejectNested(pos, "SUB")
	p.requireName("the SUB")
	name := p.curToken.Literal
	p.nextToken() // skip name

	params := p.parseParameterList()
	defer p.enterProc(params, false)()

	static := p.parseStaticMark()
	p.expectStatementEnd(errs)

	p.openBlock(lexer.TOKEN_SUB)
	body := append(static, p.parseBlockUntil(lexer.TOKEN_END)...)
	p.closeBlock(pos, "SUB without END SUB")

	return &ast.SubDeclaration{BasePos: pos, Name: name, Params: params, Body: body}
}

// parseFunctionDeclaration parses FUNCTION name(params) [AS type] … END FUNCTION.
//
// The structure is almost identical to parseSubDeclaration with one addition:
// the optional "AS type" return-type annotation. In Go output, this annotation
// becomes the function's return type. Without it, the return type is inferred
// from the function name's suffix character or defaults to float32.
//
// A student exercise: notice that both parseSubDeclaration and
// parseFunctionDeclaration call parseParameterList and parseBlockUntil with
// the same logic. A future refactor could extract a shared "parseCallable"
// helper that handles both cases — but only if the shared logic grows large
// enough to justify the indirection.
func (p *Parser) parseFunctionDeclaration() ast.Statement {
	pos := p.curPos()
	errs := len(p.errors)
	p.nextToken() // skip FUNCTION
	p.rejectNested(pos, "FUNCTION")
	namePos := p.curPos()
	p.requireName("the FUNCTION")
	name := p.curToken.Literal
	p.nextToken() // skip name

	params := p.parseParameterList()
	defer p.enterProc(params, false)()

	retType := ""
	if p.curTokenIs(lexer.TOKEN_AS) {
		p.nextToken() // skip AS
		retType = strings.ToUpper(p.curToken.Literal)
		p.checkSuffix(namePos, name, retType)
		p.nextToken()
	}

	static := p.parseStaticMark()
	p.expectStatementEnd(errs)

	p.openBlock(lexer.TOKEN_FUNCTION)
	body := append(static, p.parseBlockUntil(lexer.TOKEN_END)...)
	p.closeBlock(pos, "FUNCTION without END FUNCTION")

	return &ast.FunctionDeclaration{
		BasePos: pos, Name: name, Params: params, ReturnType: retType, Body: body,
	}
}

// rejectNested reports a procedure inside of another one.
func (p *Parser) rejectNested(pos ast.Position, what string) {
	if p.recs.proc != nil {
		p.addErrorAt(pos, "%s inside of another procedure: is an END SUB or END FUNCTION missing?", what)
	}
}

func (p *Parser) parseDeclare() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip DECLARE

	if p.curTokenIs(lexer.TOKEN_SUB) {
		p.nextToken() // skip SUB
		p.requireName("the SUB")
		name := p.curToken.Literal
		p.nextToken()
		params := p.parseParameterList()
		return &ast.SubDeclaration{BasePos: pos, Name: name, Params: params, IsForward: true}
	}

	if p.curTokenIs(lexer.TOKEN_FUNCTION) {
		p.nextToken() // skip FUNCTION
		namePos := p.curPos()
		p.requireName("the FUNCTION")
		name := p.curToken.Literal
		p.nextToken()
		params := p.parseParameterList()
		retType := ""
		if p.curTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			retType = strings.ToUpper(p.curToken.Literal)
			p.checkSuffix(namePos, name, retType)
			p.nextToken()
		}
		return &ast.FunctionDeclaration{
			BasePos: pos, Name: name, Params: params, ReturnType: retType, IsForward: true,
		}
	}

	p.addError("expected SUB or FUNCTION after DECLARE")
	p.skipToEndOfLine()
	return nil
}

// parseParameterList parses a parenthesised formal-parameter list.
//
// The list is optional: if the current token is not '(' there are no
// parameters and an empty slice is returned. This handles:
//
//	SUB Greet            ← no parameter list at all
//	SUB Greet()          ← explicit empty list
//	SUB Greet(name$)     ← one parameter
//	SUB Fill(arr() AS INTEGER, n AS INTEGER) ← array parameter + scalar
//
// The "()" after a parameter name signals that the parameter is an array
// (passed by reference). This is syntactic sugar; the parameter is still
// stored as a regular Parameter with a name like "arr".
//
// BYVAL is the only modifier handled here. BASIC's default passing convention
// is by reference (a pointer to the caller's variable), so BYVAL is the
// exception, not the rule. The IsByVal flag in the resulting Parameter lets
// the code generator emit the correct Go pointer/value semantics.
func (p *Parser) parseParameterList() []ast.Parameter {
	var params []ast.Parameter

	if !p.curTokenIs(lexer.TOKEN_LPAREN) {
		return params
	}
	p.nextToken() // skip (

	if p.curTokenIs(lexer.TOKEN_RPAREN) {
		p.nextToken()
		return params
	}

	for {
		param := ast.Parameter{BasePos: p.curPos()}

		if p.curTokenIs(lexer.TOKEN_BYVAL) {
			param.IsByVal = true
			p.nextToken()
		}

		p.requireName("a parameter")
		param.Name = p.curToken.Literal
		p.nextToken()

		// Handle array parameter marker: paramName() — the () indicates the param
		// is passed as an array reference (e.g., SUB Foo (arr() AS Integer))
		if p.curTokenIs(lexer.TOKEN_LPAREN) {
			param.IsArray = true
			p.nextToken() // skip (
			if p.curTokenIs(lexer.TOKEN_INTEGER) && p.peekTokenIs(lexer.TOKEN_RPAREN) {
				p.nextToken() // Turbo BASIC: the number of dimensions, SUB T(A(1))
			}
			p.closeParen()
		}

		if p.curTokenIs(lexer.TOKEN_AS) {
			p.nextToken()
			param.Type = strings.ToUpper(p.curToken.Literal)
			p.checkSuffix(param.BasePos, param.Name, param.Type)
			p.nextToken()
		}

		params = append(params, param)

		if !p.curTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}

	p.closeParen()

	return params
}

func (p *Parser) parseDefStatement() ast.Statement {
	pos := p.curPos()
	errs := len(p.errors)
	p.nextToken() // skip DEF

	if !p.curTokenIs(lexer.TOKEN_FN) && !p.curTokenIs(lexer.TOKEN_IDENTIFIER) {
		p.addError("expected FN after DEF")
		p.skipToEndOfLine()
		return nil
	}

	// Handle DEF SEG [= segment]
	if strings.ToUpper(p.curToken.Literal) == "SEG" {
		p.nextToken()
		if p.curTokenIs(lexer.TOKEN_EQ) {
			p.nextToken()                  // skip =
			p.parseExpression(PREC_LOWEST) // consume but discard segment address
		}
		return &ast.RemStatement{BasePos: pos, Text: "DEF SEG"}
	}

	// DEF FN
	var name string
	if p.curTokenIs(lexer.TOKEN_FN) {
		base, suffix := p.parseFnName()
		name = base + suffix
	} else {
		name = p.curToken.Literal
		if !strings.HasPrefix(strings.ToUpper(name), "FN") {
			p.addError("expected FN after DEF, got %q", name)
		}
		p.nextToken()
	}

	params := p.parseParameterList()
	defer p.enterProc(params, true)()

	// Single-line form: DEF FNname(x) = expression
	if p.curTokenIs(lexer.TOKEN_EQ) {
		p.nextToken() // skip =
		expr := p.parseExpression(PREC_LOWEST)
		return &ast.DefFnDeclaration{BasePos: pos, Name: name, Params: params, SingleLineExpr: expr}
	}

	// Multi-line form
	static := p.parseStaticMark()
	p.expectStatementEnd(errs)
	p.openBlock(lexer.TOKEN_DEF)
	body := append(static, p.parseBlockUntil(lexer.TOKEN_END)...)
	p.closeBlock(pos, "DEF FN without END DEF")

	return &ast.DefFnDeclaration{BasePos: pos, Name: name, Params: params, Body: body}
}

func (p *Parser) parseDataStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip DATA

	var values []ast.Expression
	for more := true; more; {
		if p.curTokenIs(lexer.TOKEN_COMMA) || p.atDataEnd() {
			// An empty item, as in DATA A,,B, after a last comma or in DATA alone.
			values = append(values, &ast.StringLiteral{BasePos: p.curPos()})
		} else if val := p.parseDataValue(); val != nil {
			values = append(values, val)
		}
		if more = p.curTokenIs(lexer.TOKEN_COMMA); more {
			p.nextToken()
		}
	}

	return &ast.DataStatement{BasePos: pos, Values: values}
}

// atDataEnd is atStatementEnd for DATA: ELSE and comments do not end it,
// because in unquoted DATA text they are ordinary characters.
func (p *Parser) atDataEnd() bool {
	return p.curTokenIs(lexer.TOKEN_EOL) || p.curTokenIs(lexer.TOKEN_EOF) || p.curTokenIs(lexer.TOKEN_COLON)
}

// parseDataValue reads a single DATA item. Quoted strings and numeric literals
// are parsed normally. Unquoted strings (identifiers, operators, etc.) are
// collected as a raw string value up to the next comma, colon or end of line.
func (p *Parser) parseDataValue() ast.Expression {
	valPos, text := p.curPos(), p.curToken.DataText
	switch p.curToken.Type {
	case lexer.TOKEN_STRING:
		val := p.parseStringLiteral()
		if s, ok := val.(*ast.StringLiteral); ok {
			s.Quoted = text == ""
		}
		return val
	case lexer.TOKEN_INTEGER, lexer.TOKEN_LONG, lexer.TOKEN_SINGLE, lexer.TOKEN_DOUBLE:
		if tooLarge(p.curToken.Literal) { // READ A$ can read it
			p.nextToken()
			return &ast.StringLiteral{BasePos: valPos, Value: text}
		}
		num := p.parseNumberLiteral()
		if nl, ok := num.(*ast.NumberLiteral); ok {
			nl.DataText = text
		}
		return num
	case lexer.TOKEN_MINUS:
		// Negative numeric literal
		p.nextToken()
		if p.curTokenIs(lexer.TOKEN_INTEGER) || p.curTokenIs(lexer.TOKEN_LONG) ||
			p.curTokenIs(lexer.TOKEN_SINGLE) || p.curTokenIs(lexer.TOKEN_DOUBLE) {
			if tooLarge(p.curToken.Literal) {
				p.nextToken()
				return &ast.StringLiteral{BasePos: valPos, Value: text}
			}
			num := p.parseNumberLiteral()
			if nl, ok := num.(*ast.NumberLiteral); ok {
				nl.Value, nl.DataText = -nl.Value, text
				return nl
			}
		}
		return &ast.StringLiteral{BasePos: valPos, Value: "-"}
	default:
		// Unquoted DATA value: collect all tokens up to comma/EOL as a raw string
		var sb strings.Builder
		for !p.atDataEnd() && !p.curTokenIs(lexer.TOKEN_COMMA) {
			if sb.Len() > 0 {
				sb.WriteByte(' ')
			}
			sb.WriteString(p.curRaw)
			p.nextToken()
		}
		raw := strings.TrimSpace(sb.String())
		if raw == "" {
			return nil
		}
		return &ast.StringLiteral{BasePos: valPos, Value: raw}
	}
}

// tooLarge reports whether a number does not fit in a DOUBLE.
func tooLarge(literal string) bool {
	_, err := strconv.ParseFloat(strings.Replace(strings.ToUpper(strings.TrimRight(literal, typeSuffixes)), "D", "E", 1), 64)
	return errors.Is(err, strconv.ErrRange)
}

func (p *Parser) parseReadStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip READ

	vars := p.parseExpressionList()
	return &ast.ReadStatement{BasePos: pos, Variables: vars}
}

func (p *Parser) parseRestoreStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip RESTORE

	target := ""
	if p.curTokenIs(lexer.TOKEN_IDENTIFIER) || p.curTokenIs(lexer.TOKEN_INTEGER) {
		target = p.curToken.Literal
		p.nextToken()
	}

	return &ast.RestoreStatement{BasePos: pos, Target: target}
}

func (p *Parser) parseSwapStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip SWAP

	var1 := p.parseExpression(PREC_LOWEST)
	if !p.curTokenIs(lexer.TOKEN_COMMA) {
		p.addError("expected comma in SWAP")
	} else {
		p.nextToken()
	}
	var2 := p.parseExpression(PREC_LOWEST)

	return &ast.SwapStatement{BasePos: pos, Var1: var1, Var2: var2}
}

func (p *Parser) parseIncrDecrStatement(isIncr bool) ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip INCR/DECR

	variable := p.parseExpression(PREC_LOWEST)
	var amount ast.Expression
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		p.nextToken()
		amount = p.parseExpression(PREC_LOWEST)
	}

	if isIncr {
		return &ast.IncrStatement{BasePos: pos, Variable: variable, Amount: amount}
	}
	return &ast.DecrStatement{BasePos: pos, Variable: variable, Amount: amount}
}

func (p *Parser) parseEraseStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip ERASE

	var names []string
	for {
		p.requireName("an array")
		names = append(names, p.curToken.Literal)
		p.nextToken()
		if !p.curTokenIs(lexer.TOKEN_COMMA) {
			break
		}
		p.nextToken()
	}

	return &ast.EraseStatement{BasePos: pos, Names: names}
}

func (p *Parser) parseConstStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip CONST
	errs := len(p.errors)
	p.requireName("a constant")
	if len(p.errors) > errs {
		p.skipToEndOfLine()
		return nil
	}
	name, raw := p.curToken.Literal, p.curRaw
	p.nextToken() // skip name
	p.require(lexer.TOKEN_EQ, "=")
	val := withTypeOf(raw, name, p.parseExpression(PREC_LOWEST))
	if p.curTokenIs(lexer.TOKEN_COMMA) {
		// CONST A = 1, B = 2 is read as CONST A = 1: CONST B = 2.
		next := p.peekToken
		next.Literal = p.peekRaw
		p.injected = append([]lexer.Token{next}, p.injected...)
		p.curToken.Type = lexer.TOKEN_COLON
		p.peekToken = lexer.Token{Type: lexer.TOKEN_CONST, Literal: "CONST", Line: next.Line, Column: next.Column}
	}
	return &ast.ConstStatement{BasePos: pos, Name: name, Value: val}
}
