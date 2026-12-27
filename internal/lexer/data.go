package lexer

import (
	"regexp"
	"strings"
)

// dataNumber matches an unquoted DATA item that is a number, with an optional
// comment after it.
var dataNumber = regexp.MustCompile(`^-?[ \t]*([0-9]+\.?[0-9]*|\.[0-9]+)([EeDd][+-]?[0-9]+)?[%&!#]?[ \t]*('.*)?$`)

// readDataText reads an unquoted text item of a DATA statement as it is
// written, up to the next comma, colon or end of line. Quotes, keywords and
// operators have no meaning in it. It returns false, and reads nothing, when
// the next token is a comma, a quoted string, a number, or a comment after a
// complete item.
func (l *Lexer) readDataText() (string, bool) {
	if l.ch == ',' || l.ch == '"' {
		return "", false
	}
	if l.ch == '\'' {
		// After a number or a quoted string this is a comment. At the start of
		// an item, after DATA or a comma, it is text.
		before := strings.TrimRight(l.input[:l.pos], " \t")
		if c := before[len(before)-1]; c != ',' && !isLetter(c) {
			return "", false
		}
	}
	rest := l.input[l.pos:]
	if i := strings.IndexAny(rest, "\r\n"); i >= 0 {
		rest = rest[:i]
	}
	item := rest
	if i := strings.IndexAny(rest, ",:"); i >= 0 {
		item = rest[:i]
	}
	// The minus of a negative number is a token of its own.
	if m := dataNumber.FindStringSubmatch(item); m != nil {
		l.dataText = strings.TrimRight(strings.TrimSuffix(item, m[3]), " \t")
		return "", false
	}
	for i := 0; i < len(item); i++ {
		l.readChar()
	}
	return strings.TrimRight(item, " \t"), true
}

// afterPercent reports whether the keyword tok follows a percent sign, which
// makes it the name of a constant (%DATA). The cursor is directly after tok.
func (l *Lexer) afterPercent(tok Token) bool {
	before := strings.TrimRight(l.input[:l.pos-len(tok.Literal)], " \t")
	return strings.HasSuffix(before, "%")
}
