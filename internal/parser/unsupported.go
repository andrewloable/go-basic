package parser

import (
	"regexp"
	"strings"

	"github.com/andrewloable/go-basic/internal/ast"
	"github.com/andrewloable/go-basic/internal/lexer"
)

// ---------------------------------------------------------------------------
// Statements and functions that go-basic does not support
//
// They are reported here and not in the backends, so that both backends reject
// them and the message has the line of the BASIC source.
// ---------------------------------------------------------------------------

// isUnsupportedFunction reports whether the upper-cased name is a function of
// BASIC that go-basic does not have.
func isUnsupportedFunction(name string) bool {
	switch name {
	case "DIR$", "INSTAT", "SCREEN", "VARPTR", "VARPTR$", "VARSEG", "INP",
		"ENDMEM", "ERDEV", "ERDEV$", "IOCTL$", "FILEATTR", "SETMEM", "LPOS", "REG", "SADD",
		"CVMS", "CVMD", "MKMS$", "MKMD$", "CVSMBF", "CVDMBF", "MKSMBF$", "MKDMBF$":
		return true
	}
	return false
}

// rejectFunction reports the function name at pos if it is not supported. The
// caller has checked that the program does not define this name itself.
func (p *Parser) rejectFunction(pos ast.Position, name string) {
	upper := strings.ToUpper(name)
	if upper == "SCREEN" {
		p.addErrorAt(pos, "the function SCREEN is not supported") // the statement is
	} else if isUnsupportedFunction(upper) || isUnsupportedFunction(strings.TrimRight(upper, typeSuffixes)) {
		p.addErrorAt(pos, "%s is not supported", upper)
	}
}

// isExtension reports whether name is a word of Turbo BASIC or go-basic that
// QuickBASIC does not have. Programs written for it use such names for procedures.
func isExtension(name string) bool {
	switch name {
	case "CEIL", "EXP2", "EXP10", "LOG2", "LOG10", "BIN$", "TRIM$", "DELAY", "INCR", "DECR", "MTIMER":
		return true
	}
	return false
}

// isDevice reports whether name is a function of the light pen or the joystick.
func isDevice(name string) bool { return name == "PEN" || name == "STICK" || name == "STRIG" }

// scanOwnNames returns the upper-cased names of unsupported functions, of
// extensions and of the light pen and joystick that the program defines itself, as an array, a variable, a
// parameter, a constant or a procedure.
func (s *nameScan) scanOwnNames() map[string]bool {
	own := make(map[string]bool)
	add := func(i int) {
		if i < len(s.tokens) {
			name := strings.ToUpper(s.tokens[i].Literal)
			base := strings.TrimRight(name, typeSuffixes)
			if isUnsupportedFunction(name) || isUnsupportedFunction(base) || isExtension(name) || isExtension(base) {
				own[name] = true
			}
			if isDevice(base) { // STICK and STICK% can be the same name
				own[base] = true
				for _, suffix := range typeSuffixes {
					own[base+string(suffix)] = true
				}
			}
		}
	}
	for i := range s.tokens {
		prev := s.typeOf(i - 1)
		switch s.typeOf(i) {
		case lexer.TOKEN_FUNCTION: // CEIL and CEIL! can be the same name
			if i+1 < len(s.tokens) {
				base := strings.TrimRight(strings.ToUpper(s.tokens[i+1].Literal), typeSuffixes)
				if isExtension(base) || isExtension(base+"$") {
					own[base] = true
					for _, suffix := range typeSuffixes {
						own[base+string(suffix)] = true
					}
				}
			}
		case lexer.TOKEN_INCR, lexer.TOKEN_DECR, lexer.TOKEN_MTIMER:
			// The statement starts with the word, and INCR and DECR need a variable.
			next := s.typeOf(i + 1)
			if next == lexer.TOKEN_EQ || s.typeOf(i) != lexer.TOKEN_MTIMER && !s.startsStatement(i) {
				own[strings.TrimRight(strings.ToUpper(s.tokens[i].Literal), typeSuffixes)] = true
			}
		}
		if name := strings.ToUpper(s.tokens[i].Literal); prev == lexer.TOKEN_SUB && (name == "LOCK" || name == "UNLOCK") {
			own[name] = true // SUB LOCK (F)
		}
		switch s.typeOf(i) {
		case lexer.TOKEN_DIM, lexer.TOKEN_REDIM, lexer.TOKEN_SHARED, lexer.TOKEN_STATIC,
			lexer.TOKEN_LOCAL, lexer.TOKEN_COMMON, lexer.TOKEN_CONST:
			s.eachDeclared(i, 0, add)
		case lexer.TOKEN_SUB, lexer.TOKEN_FUNCTION, lexer.TOKEN_DEF:
			if prev != lexer.TOKEN_END && prev != lexer.TOKEN_EXIT {
				s.eachDeclared(i, 1, add)
			}
		case lexer.TOKEN_IDENTIFIER: // ENDMEM = 5 makes a variable
			if name := strings.ToUpper(s.tokens[i].Literal); isExtension(name) {
				break // CEIL = 5: the function CEIL(X) stays
			}
			if strings.EqualFold(s.tokens[i].Literal, "REG") && s.typeOf(i+1) == lexer.TOKEN_LPAREN && s.startsStatement(i) {
				add(i) // REG(1) = 5: no word of QuickBASIC, and the statement of Turbo BASIC has no parentheses
			}
			if s.typeOf(i+1) == lexer.TOKEN_EQ && (s.startsStatement(i) || prev == lexer.TOKEN_LET || prev == lexer.TOKEN_FOR) {
				add(i)
			}
		}
	}
	return own
}

// eachDeclared calls add for the index of each name that the declaration at
// token i lists: those that are inside at most depth parentheses.
func (s *nameScan) eachDeclared(i, depth int, add func(i int)) {
	isDef := s.typeOf(i) == lexer.TOKEN_DEF
	add(i + 1)
	for i++; !isStatementEnd(s.typeOf(i)); i++ {
		switch s.typeOf(i) {
		case lexer.TOKEN_LPAREN:
			depth--
			if depth == 0 {
				add(i + 1) // the first parameter
			}
		case lexer.TOKEN_RPAREN:
			depth++
		case lexer.TOKEN_COMMA, lexer.TOKEN_SHARED, lexer.TOKEN_BYVAL:
			if depth == 0 {
				add(i + 1)
			}
		case lexer.TOKEN_EQ:
			if isDef {
				return // the expression of DEF FN
			}
		}
	}
}

// isOwnName reports whether the keyword t is a name that the program defines.
// Then it is no keyword. next is the type of the token after it: with a name
// SCREEN, "SCREEN 9" is still the statement.
func (p *Parser) isOwnName(t lexer.Token) bool {
	switch t.Type {
	case lexer.TOKEN_INCR, lexer.TOKEN_DECR, lexer.TOKEN_MTIMER:
		return p.ownNames[strings.TrimRight(strings.ToUpper(t.Literal), typeSuffixes)]
	case lexer.TOKEN_INP, lexer.TOKEN_INSTAT, lexer.TOKEN_VARPTR, lexer.TOKEN_VARSEG:
		return p.ownNames[strings.ToUpper(t.Literal)]
	case lexer.TOKEN_SCREEN:
		if !p.ownNames["SCREEN"] {
			return false
		}
		next := p.following(0).Type
		return next == lexer.TOKEN_LPAREN || next == lexer.TOKEN_EQ
	}
	return false
}

// includeComment matches the text of a comment with the $INCLUDE of QBasic.
var includeComment = regexp.MustCompile(`(?i)^\s*\$INCLUDE\s*:\s*'`)

// checkComment reports '$INCLUDE: 'file' when the current token is this comment,
// and executes '$DYNAMIC and '$STATIC.
// Ignoring it would lose code.
func (p *Parser) checkComment() {
	if p.curTokenIs(lexer.TOKEN_COMMENT) && !p.skipping {
		switch text := strings.ToUpper(strings.TrimSpace(p.curToken.Literal)); {
		case strings.HasPrefix(text, "$DYNAMIC"):
			p.dynamic = true
		case strings.HasPrefix(text, "$STATIC"):
			p.dynamic = false
		}
	}
	if p.curTokenIs(lexer.TOKEN_COMMENT) && !p.skipping && includeComment.MatchString(p.curToken.Literal) {
		p.addError("$INCLUDE is not supported")
	}
}

// exitBlocks holds, for each kind of EXIT, the blocks that it can leave, as they
// are in openBlocks, and their description.
var exitBlocks = map[string]struct {
	closers []lexer.TokenType
	name    string
}{
	"FOR":      {[]lexer.TokenType{lexer.TOKEN_NEXT}, "a FOR loop"},
	"DO":       {[]lexer.TokenType{lexer.TOKEN_LOOP}, "a DO loop"},
	"WHILE":    {[]lexer.TokenType{lexer.TOKEN_WEND}, "a WHILE loop"},
	"LOOP":     {[]lexer.TokenType{lexer.TOKEN_LOOP, lexer.TOKEN_WEND}, "a loop (DO or WHILE)"},
	"SUB":      {[]lexer.TokenType{lexer.TOKEN_SUB}, "a SUB"},
	"FUNCTION": {[]lexer.TokenType{lexer.TOKEN_FUNCTION}, "a FUNCTION"},
	"DEF":      {[]lexer.TokenType{lexer.TOKEN_DEF}, "a DEF FN"},
	"SELECT":   {[]lexer.TokenType{lexer.TOKEN_SELECT}, "a SELECT CASE block"},
	"IF":       {[]lexer.TokenType{lexer.TOKEN_IF}, "an IF block"},
}

// checkExit reports an EXIT at pos that is outside of the block it names.
func (p *Parser) checkExit(pos ast.Position, exitType string) {
	block := exitBlocks[exitType]
	for _, open := range p.openBlocks {
		for _, closer := range block.closers {
			if open == closer {
				return
			}
		}
	}
	p.addErrorAt(pos, "EXIT %s outside of %s", exitType, block.name)
}

// parseShellStatement parses SHELL command.
func (p *Parser) parseShellStatement() ast.Statement {
	pos := p.curPos()
	p.nextToken() // skip SHELL
	if p.atStatementEnd() {
		p.addErrorAt(pos, "SHELL without a command is not supported")
		return nil
	}
	return &ast.ShellStatement{BasePos: pos, Command: p.parseExpression(PREC_LOWEST)}
}

// parseKeyStatement parses KEY ON and KEY OFF, which have no effect: there is no
// line with the function keys. The other forms of KEY are not supported.
func (p *Parser) parseKeyStatement() ast.Statement {
	pos := p.curPos()
	if !p.peekTokenIs(lexer.TOKEN_ON) && !strings.EqualFold(p.peekRaw, "OFF") {
		p.addError("unexpected token: %s (%q)", lexer.TokenName(p.curToken.Type), p.curToken.Literal)
		p.nextToken()
		return nil
	}
	p.nextToken() // skip KEY
	text := "KEY " + strings.ToUpper(p.curRaw)
	p.nextToken() // skip ON or OFF
	return &ast.RemStatement{BasePos: pos, Text: text}
}
