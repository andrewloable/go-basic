// print.go — PRINT, PRINT #, WRITE and STR$: the text of numbers and the
// position in the output line.

package runtime

import (
	"io"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"
)

// zoneWidth is the number of columns of a PRINT zone (the comma separator).
const zoneWidth = 14

// ---------------------------------------------------------------------------
// Numbers
// ---------------------------------------------------------------------------

// FormatNumber7 returns the text of a SINGLE: at most 7 digits, no padding.
func FormatNumber7(v float64) string { return formatFloat(v, 7, 32, 'E') }

// FormatNumber16 returns the text of a DOUBLE: at most 16 digits, no padding.
func FormatNumber16(v float64) string { return formatFloat(v, 16, 64, 'D') }

// formatFloat returns the shortest text that gives the value v of bits bits
// again, rounded if it has more than digits digits. It uses the plain form if
// that needs at most digits places on each side of the decimal point, and the
// form d.dddE+dd, with the letter exp, otherwise.
func formatFloat(v float64, digits, bits int, exp byte) string {
	if v == 0 {
		return "0" // also for -0
	}
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	sign := ""
	if v < 0 {
		sign = "-"
	}
	// d.ddde±dd
	mantissa, power, _ := strings.Cut(strconv.FormatFloat(math.Abs(v), 'e', -1, bits), "e")
	if len(mantissa) > digits+1 { // digits and the point
		mantissa, power, _ = strings.Cut(strconv.FormatFloat(math.Abs(v), 'e', digits-1, 64), "e")
	}
	d := strings.TrimRight(strings.Replace(mantissa, ".", "", 1), "0")
	e, _ := strconv.Atoi(power)

	switch {
	case e >= digits || len(d)-1-e > digits:
		if len(d) > 1 {
			d = d[:1] + "." + d[1:]
		}
		return sign + d + string(exp) + power
	case e < 0:
		return sign + "." + strings.Repeat("0", -e-1) + d
	case len(d) <= e+1:
		return sign + d + strings.Repeat("0", e+1-len(d))
	default:
		return sign + d[:e+1] + "." + d[e+1:]
	}
}

// NumStr returns the text of a number with a blank in the place of the sign if
// it is not negative, as STR$ does.
func NumStr(v any) string {
	var s string
	switch n := v.(type) {
	case int:
		s = strconv.Itoa(n)
	case int16:
		s = strconv.Itoa(int(n))
	case int32:
		s = strconv.Itoa(int(n))
	case int64:
		s = strconv.FormatInt(n, 10)
	case float32:
		s = FormatNumber7(float64(n))
	default:
		s = FormatNumber16(valueToFloat(v))
	}
	if s[0] == '-' {
		return s
	}
	return " " + s
}

// ---------------------------------------------------------------------------
// Printer
// ---------------------------------------------------------------------------

// Printer writes PRINT items and keeps the column of the output line.
type Printer struct {
	w   io.Writer // nil: the window or os.Stdout, see writeScreen
	eol string
	col int // 0-based

	width int // columns of the screen, 0 for a file: its lines have no limit
	row   int // of the screen, 0-based
	last  int // the last row of the text window: it scrolls from there
	rows  int // of the screen

	holding bool   // between Hold and Show
	held    []byte // the text since Hold
}

const (
	screenWidth = 80 // in text mode
	screenRows  = 25
)

// Out is the screen.
var Out = NewScreenPrinter(nil)

// NewPrinter returns a Printer that writes to w, or to os.Stdout if w is nil,
// and ends its lines with eol.
func NewPrinter(w io.Writer, eol string) *Printer { return &Printer{w: w, eol: eol} }

// NewScreenPrinter returns a Printer with the line width of the text screen. It
// writes to w, or to os.Stdout if w is nil.
func NewScreenPrinter(w io.Writer) *Printer {
	return &Printer{w: w, eol: "\n", width: screenWidth, last: screenRows - 2, rows: screenRows}
}

// Hold makes the Printer keep the text until Show or Newline, so that a PRINT
// statement writes all of its text at once. Until then nothing may run that
// uses the screen, waits, or ends the program, except an error: asBasicError
// shows the text.
func (p *Printer) Hold() { p.holding = true }

// Show writes the text since Hold.
func (p *Printer) Show() {
	p.holding = false
	if len(p.held) > 0 {
		s := string(p.held)
		p.held = p.held[:0]
		p.send(s)
	}
}

// HoldItem is Hold and Item. Unlike a call of Hold before Item, it holds nothing
// while the program calculates v.
func (p *Printer) HoldItem(v any) {
	p.Hold()
	p.Item(v)
}

// Item prints a string as it is, and a number with a blank after it.
func (p *Printer) Item(v any) {
	s, ok := v.(string)
	if !ok {
		s = NumStr(v) + " "
	}
	p.text(s)
}

// Comma moves to the next print zone, always by at least one column. On the
// screen, a zone that does not fit on the line is the first one of the next line.
func (p *Printer) Comma() {
	n := zoneWidth - p.col%zoneWidth
	if p.width > 0 && p.col+n+zoneWidth > p.width {
		p.write(p.eol)
		return
	}
	p.Spc(n)
}

// Tab moves to column n (1-based), on the next line if the column is passed. A
// column after the end of the screen line counts from its start again.
func (p *Printer) Tab(n int) {
	n = max(n, 1)
	if p.width > 0 {
		n = (n-1)%p.width + 1
	}
	if p.col > n-1 {
		p.write(p.eol)
	}
	p.Spc(n - 1 - p.col)
}

// Spc prints n blanks, on the screen less than a line.
func (p *Printer) Spc(n int) {
	if p.width > 0 {
		n %= p.width
	}
	p.write(Spc(n))
}

// Newline ends the line and the PRINT statement.
func (p *Printer) Newline() {
	p.write(p.eol)
	p.Show()
}

// Write is the WRITE statement: commas between the values, strings in quotes,
// numbers without blanks.
func (p *Printer) Write(values ...any) {
	p.Hold()
	for i, v := range values {
		if i > 0 {
			p.write(",")
		}
		if s, ok := v.(string); ok {
			p.text(`"` + strings.ReplaceAll(s, `"`, `""`) + `"`)
		} else {
			p.text(strings.TrimSpace(NumStr(v)))
		}
	}
	p.Newline()
}

// Flush writes the buffered text of a file and returns the first write error.
func (p *Printer) Flush() error {
	if w, ok := p.w.(interface{ Flush() error }); ok {
		return w.Flush()
	}
	return nil
}

// ResetColumn sets the column (0-based) after something else has moved the
// cursor: LOCATE or CLS.
func (p *Printer) ResetColumn(col int) { p.col = max(col, 0) }

// Entered follows the cursor after the user has typed line and the Enter key.
// With stay, as in INPUT ; A, the cursor stays behind the text.
func (p *Printer) Entered(line string, stay bool) {
	p.advance(len(line))
	if stay {
		return
	}
	p.col = 0
	p.nextRow()
}

// Pos returns the column of the cursor (1-based): POS(0).
func (p *Printer) Pos() int { return p.col + 1 }

// Row returns the row of the cursor (1-based): CSRLIN.
func (p *Printer) Row() int { return p.row + 1 }

// setScreen sets the line width of a new screen and moves the cursor to its start.
func (p *Printer) setScreen(width int) { p.width, p.col, p.row = width, 0, 0 }

// advance moves the cursor by n characters. The screen continues a long line on
// the next one.
func (p *Printer) advance(n int) {
	p.col += n
	for p.width > 0 && p.col >= p.width {
		p.col -= p.width
		p.nextRow()
	}
}

// nextRow moves down, or the screen scrolls: see TextBuffer.nextRowLocked.
func (p *Printer) nextRow() {
	if p.row == p.last || p.row == p.rows-1 {
		p.row = p.last
	} else {
		p.row++
	}
}

// text prints one item. As in BASIC, an item that does not fit on the rest of the
// screen line starts on the next one.
func (p *Printer) text(s string) {
	n := strings.IndexByte(s, '\n')
	if n < 0 {
		n = len(s)
	}
	if p.width > 0 && p.col > 0 && p.col+n > p.width && p.w == nil && (IsTextWriterActive() || isTerminal(os.Stdout)) {
		p.write(p.eol)
	}
	p.write(s)
}

func (p *Printer) write(s string) {
	// The characters that need more than a copy: only then ask what the output is.
	window, terminal := false, false
	if p.w == nil && (p.width > 0 && p.col+len(s) >= p.width || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' && r != '\n' && r != '\r' || r > '~' })) {
		window = IsTextWriterActive()
		terminal = !window && isTerminal(os.Stdout)
	}
	begin := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\n':
			p.col = 0
			p.nextRow()
		case c == '\r':
			p.col = 0
		case c == '\a': // the bell does not move the cursor
		case c == '\t' && p.width > 0:
			p.advance(8 - p.col%8)
		case (window || terminal) && (c == 11 || c == 12 || c >= 28 && c <= 31):
			p.put(encode(s[begin:i], terminal))
			begin = i + 1
			p.control(c, window)
		default:
			row := p.row
			p.advance(1)
			// A terminal waits for the next character. BASIC does so only in the last row.
			if terminal && p.col == 0 && p.width > 0 && row != p.last {
				p.put(encode(s[begin:i+1], true) + p.eol)
				begin = i + 1
			}
		}
	}
	p.put(encode(s[begin:], terminal))
}

// put writes s, or keeps it after Hold.
func (p *Printer) put(s string) {
	if p.holding {
		p.held = append(p.held, s...)
	} else if s != "" {
		p.send(s)
	}
}

// control executes a character that moves the cursor of the screen or clears it.
func (p *Printer) control(c byte, window bool) {
	move := ""
	switch {
	case c == 12:
		held := p.holding
		p.Show()
		Cls(-1)
		p.holding = held
		return
	case c == 11:
		p.row, p.col = 0, 0
		move = AnsiLocate(1, 1)
	case c == 28 && p.col < p.width-1:
		p.col++
		move = "\033[C"
	case c == 28 && p.row < p.last:
		p.row, p.col = p.row+1, 0
		move = "\033[E"
	case c == 29 && p.col > 0:
		p.col--
		move = "\033[D"
	case c == 29 && p.row > 0:
		p.row, p.col = p.row-1, p.width-1
		move = "\033[A\033[" + strconv.Itoa(p.width) + "G"
	case c == 30 && p.row > 0:
		p.row--
		move = "\033[A"
	case c == 31 && p.row < p.last:
		p.row++
		move = "\033[B"
	}
	if window && move != "" {
		move = AnsiLocate(p.row+1, p.col+1)
	}
	p.put(move)
}

// lowGlyphs are the pictures of the characters 1 to 31 and 127 for a terminal. The
// characters with an effect stay as they are.
var lowGlyphs = strings.NewReplacer(func() (pairs []string) {
	for i, r := range []rune("☺☻♥♦♣♠\a\b\t\n\v\f\r♫☼►◄↕‼¶§▬↨↑↓→←") {
		if r >= ' ' {
			pairs = append(pairs, string(rune(i+1)), string(r))
		}
	}
	return append(pairs, "\x7f", "⌂")
}()...)

// encode converts BASIC text for a terminal.
func encode(s string, terminal bool) string {
	if !terminal {
		return s
	}
	return lowGlyphs.Replace(cp437ToUTF8(s))
}

// send writes s to the file or to the screen.
func (p *Printer) send(s string) {
	if p.w != nil {
		io.WriteString(p.w, s)
		return
	}
	writeScreen(s)
}

// isTerminal reports whether f is a terminal and not a file or a pipe.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// cp437 holds the characters 128 to 255 of code page 437.
var cp437 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜ¢£¥₧ƒ" +
	"áíóúñÑªº¿⌐¬½¼¡«»░▒▓│┤╡╢╖╕╣║╗╝╜╛┐" +
	"└┴┬├─┼╞╟╚╔╩╦╠═╬╧╨╤╥╙╘╒╓╫╪┘┌█▄▌▐▀" +
	"αßΓπΣσµτΦΘΩδ∞φε∩≡±≥≤⌠⌡÷≈°∙·√ⁿ²■\u00a0")

// cp437ToUTF8 converts the bytes of a BASIC string for a UTF-8 terminal. Text
// that is already UTF-8 does not change.
func cp437ToUTF8(s string) string {
	if utf8.ValidString(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] < 128 {
			b.WriteByte(s[i])
		} else {
			b.WriteRune(cp437[s[i]-128])
		}
	}
	return b.String()
}
