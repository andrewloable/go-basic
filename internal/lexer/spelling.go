package lexer

import (
	"regexp"
	"strings"
)

// ---------------------------------------------------------------------------
// Spellings of old BASIC listings
//
// GW-BASIC did not need blanks around keywords, and had some short and some long
// forms: PRINT#1, ?, GO TO, 1TO5, THEN100. The lexer turns them into the usual
// tokens, so that no later phase has to know them.
// ---------------------------------------------------------------------------

// takesFileNumber reports whether a # directly after the keyword t starts a file
// number, as in PRINT#1. After other words it is the suffix of a DOUBLE.
func takesFileNumber(t TokenType) bool {
	switch t {
	case TOKEN_PRINT, TOKEN_INPUT, TOKEN_WRITE, TOKEN_CLOSE, TOKEN_GET, TOKEN_PUT,
		TOKEN_FIELD, TOKEN_SEEK, TOKEN_AS, TOKEN_IOCTL:
		return true
	}
	return false
}

// skipContinuation skips an underscore at the end of a line together with the
// line end, and reports whether there was one. The cursor is at the start of a
// token, so an underscore in a name, a string or a comment is not found here.
func (l *Lexer) skipContinuation() bool {
	if l.ch != '_' {
		return false
	}
	rest := strings.TrimLeft(l.input[l.readPos:], " \t")
	if rest == "" || rest[0] != '\r' && rest[0] != '\n' {
		return false
	}
	for l.ch != '\r' && l.ch != '\n' {
		l.readChar()
	}
	l.readNewline()
	l.skipWhitespace()
	return true
}

// goWord matches what follows GO in GO TO and GO SUB.
var goWord = regexp.MustCompile(`(?i)^[ \t]+(TO|SUB)(?:[^A-Z0-9_.%&!#$]|$)`)

// readGoTo reads the rest of GO TO or GO SUB, with the cursor after GO, and
// returns GOTO or GOSUB. It returns false, and reads nothing, when GO is a
// variable, as in GO = 5 and FOR I = GO TO 9.
func (l *Lexer) readGoTo() (TokenType, string, bool) {
	switch l.prevType {
	case TOKEN_EQ, TOKEN_NE, TOKEN_LT, TOKEN_GT, TOKEN_LE, TOKEN_GE, TOKEN_PLUS, TOKEN_MINUS,
		TOKEN_STAR, TOKEN_SLASH, TOKEN_BACKSLASH, TOKEN_CARET, TOKEN_LPAREN, TOKEN_COMMA, TOKEN_CASE:
		return 0, "", false
	}
	if IsKeywordOperator(l.prevType) || l.atEOF() {
		return 0, "", false
	}
	m := goWord.FindStringSubmatchIndex(l.input[l.pos:])
	if m == nil {
		return 0, "", false
	}
	word := "GO" + strings.ToUpper(l.input[l.pos+m[2]:l.pos+m[3]])
	for i := 0; i < m[3]; i++ {
		l.readChar()
	}
	return LookupIdent(word), word, true
}

var (
	jumpWord   = regexp.MustCompile(`^(THEN|ELSE|GOTO|GOSUB)([0-9]+)(?:$|ELSE)`)
	infixWord  = regexp.MustCompile(`^(TO|STEP|THEN|ELSE|GOTO|GOSUB|AND|OR|XOR|EQV|IMP|MOD)[0-9]`)
	lineNumber = regexp.MustCompile(`(?:^|[\r\n])[ \t]*([0-9]+)`)
)

// gluedKeyword returns the length of the keyword at the start of the upper-cased
// word that has a number directly after it, or 0 if the word is a name. The word
// starts at start, and the cursor is after it. Such a word is also a valid name,
// so it is only split
//   - directly after a number that is no line number, as in 1TO5, or
//   - for THEN100 and the like, if the program has a line 100.
func (l *Lexer) gluedKeyword(word string, start int) int {
	if start > 0 && start == l.numberEnd {
		if m := infixWord.FindStringSubmatch(word); m != nil {
			return len(m[1])
		}
	}
	m := jumpWord.FindStringSubmatch(word)
	if m == nil || strings.IndexByte("%&!#$", l.ch) >= 0 {
		return 0
	}
	if l.lineNumbers == nil {
		l.lineNumbers = make(map[string]bool)
		for _, n := range lineNumber.FindAllStringSubmatch(l.input, -1) {
			l.lineNumbers[n[1]] = true
		}
	}
	if l.lineNumbers[m[2]] {
		return len(m[1])
	}
	return 0
}

// boundsColon turns the colon in DIM A(5:8) into TO. tok is the token just read.
func (l *Lexer) boundsColon(tok *Token) {
	switch tok.Type {
	case TOKEN_DIM, TOKEN_REDIM, TOKEN_SHARED, TOKEN_STATIC, TOKEN_LOCAL, TOKEN_COMMON:
		l.inDecl, l.parens = true, 0
	case TOKEN_LPAREN:
		l.parens++
	case TOKEN_RPAREN:
		l.parens--
	case TOKEN_COLON:
		if l.inDecl && l.parens > 0 {
			tok.Type = TOKEN_TO
		} else {
			l.inDecl = false
		}
	case TOKEN_EOL:
		l.inDecl = false
	}
}
