// io.go — Console input/output functions for the BASIC runtime.
//
// # Compiler Design Note: BASIC's I/O Model
//
// Turbo BASIC provides a rich set of console I/O statements that are more
// powerful than Go's fmt.Println. PRINT itself is in print.go.
//
//   - PRINT — outputs values separated by commas (zone tabs) or semicolons.
//   - PRINT USING — formats output using a mini format language.
//   - INPUT — reads comma-separated values from a single line.
//   - LINE INPUT — reads a full line (no comma splitting).
//   - LOCATE r,c — moves the text cursor using ANSI escape sequences.
//   - CLS — clears the screen using ANSI escape sequences.
//   - COLOR f,b — sets foreground/background using ANSI SGR codes.
//
// # ANSI Escape Sequences
//
// ANSI escape sequences are special byte sequences that most terminals
// interpret as commands rather than visible characters. They begin with the
// ESC character (byte 0x1B, written \033 in Go) followed by '[' and a
// parameter string ending with a letter.
//
// Examples used here:
//   - "\033[row;colH"   — move cursor to row, col (LOCATE)
//   - "\033[2J\033[H"   — clear screen and home cursor (CLS)
//   - "\033[fg;bgm"     — set SGR colour attributes (COLOR)
//
// The generated code calls Locate, SetColor and Cls, which write these sequences
// to standard output.
//
// # PRINT USING Format Language
//
// PRINT USING is a mini format language embedded inside a BASIC string:
//
//   "#"     — a digit position (leading spaces for unused positions)
//   "."     — decimal point
//   ","     — thousands separator (only between # characters)
//   "+"     — force sign at leading or trailing position
//   "-"     — trailing minus for negative numbers (space for positive)
//   "$$"    — floating dollar sign (replaces leading space)
//   "**"    — asterisk fill for leading spaces
//   "**$"   — asterisk fill with floating dollar sign
//   "^^^^"  — scientific notation (appended after digit spec); "^^^^^" has room
//             for three digits of the exponent
//   "!"     — first character of string only
//   "&"     — full string
//   "\ \"   — fixed-width string field (width = chars between backslashes + 2)
//   "_x"    — output literal character x (escape)
//
// Implementing PRINT USING requires a two-pass parser: first scan the format
// string into a list of literal and field segments, then apply values to fields
// cyclically. See PrintUsing, parseNumericField, FormatNumber, FormatString.

package runtime

import (
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// PrintUsing formats a value using a BASIC PRINT USING format string.
// Format characters for numbers:
//
//	# = digit position
//	. = decimal point
//	, = thousands separator (only between #'s before decimal)
//	+ = force sign (at start or end)
//	- = trailing minus for negatives (at end)
//	$$ = floating dollar sign
//	** = asterisk fill for leading spaces
//	**$ = asterisk fill with floating dollar
//	^^^^ = scientific notation
//
// Format characters for strings:
//
//	! = first character only
//	\ \ = fixed-width field (width = number of spaces between backslashes + 2)
//	& = full string
//	_ = literal next char
//
// The format string may contain multiple fields that are reused cyclically if there are
// more values than fields. Returns the formatted string.
func PrintUsing(format string, values []interface{}) string {
	text, ok := printUsing(format, values)
	if !ok {
		Raise(13)
	}
	return text
}

// Using prints values with a format: PRINT USING. A value of the wrong type is an
// error, but the values before it are printed.
func (p *Printer) Using(format string, values []interface{}) {
	text, ok := printUsing(format, values)
	p.Item(text)
	if !ok {
		Raise(13)
	}
}

// printUsing is PrintUsing. At a value of the wrong type it returns the text before
// it and false.
func printUsing(format string, values []interface{}) (text string, ok bool) {
	if format == "" {
		Raise(5)
	}
	if len(values) == 0 {
		return "", true
	}

	// Parse the format string into a sequence of segments: either literal text
	// or format fields.
	type segment struct {
		isField bool
		text    string // literal text for non-field segments, format spec for fields
		isStr   bool   // true if the field is a string format field
	}

	var segments []segment
	var fields []int // indices into segments that are format fields

	i := 0
	fmtRunes := format // bytes, not runes: a BASIC character is one byte

	for i < len(fmtRunes) {
		ch := fmtRunes[i]

		// Check for underscore (literal escape).
		if ch == '_' {
			if i+1 < len(fmtRunes) {
				segments = append(segments, segment{isField: false, text: fmtRunes[i+1 : i+2]})
				i += 2
			} else {
				segments = append(segments, segment{isField: false, text: "_"})
				i++
			}
			continue
		}

		// Check for string format fields.
		if ch == '!' {
			idx := len(segments)
			segments = append(segments, segment{isField: true, text: "!", isStr: true})
			fields = append(fields, idx)
			i++
			continue
		}

		if ch == '&' {
			idx := len(segments)
			segments = append(segments, segment{isField: true, text: "&", isStr: true})
			fields = append(fields, idx)
			i++
			continue
		}

		if ch == '\\' {
			// Count characters between the two backslashes.
			j := i + 1
			for j < len(fmtRunes) && fmtRunes[j] == ' ' {
				j++
			}
			if j < len(fmtRunes) && fmtRunes[j] == '\\' {
				// Width = j - i + 1 (includes both backslashes).
				fieldStr := fmtRunes[i : j+1]
				idx := len(segments)
				segments = append(segments, segment{isField: true, text: fieldStr, isStr: true})
				fields = append(fields, idx)
				i = j + 1
			} else {
				// No closing backslash; treat as literal.
				segments = append(segments, segment{isField: false, text: "\\"})
				i++
			}
			continue
		}

		// Check for numeric format fields.
		if ch == '#' || ch == '+' || ch == '$' || ch == '*' || (ch == '.' && i+1 < len(fmtRunes) && fmtRunes[i+1] == '#') {
			fieldStart := i
			field := parseNumericField(fmtRunes, &i)
			if len(field) > 0 && isNumericField(field) {
				if strings.Count(field, "#")+strings.Count(field, "*") > 24 {
					Raise(5)
				}
				idx := len(segments)
				segments = append(segments, segment{isField: true, text: field, isStr: false})
				fields = append(fields, idx)
			} else {
				// Not a valid numeric field; treat the first character as literal.
				segments = append(segments, segment{isField: false, text: fmtRunes[fieldStart : fieldStart+1]})
				i = fieldStart + 1
			}
			continue
		}

		// Check for '-' at the start potentially being a numeric field isn't standard;
		// '-' is a trailing sign indicator only. Treat as literal.

		// Everything else is literal text.
		segments = append(segments, segment{isField: false, text: fmtRunes[i : i+1]})
		i++
	}

	if len(fields) == 0 {
		Raise(5) // no field for the values
	}

	// Now apply values to fields cyclically.
	var result strings.Builder
	fieldIdx := 0
	valIdx := 0

	for valIdx < len(values) {
		// Output segments from the current position in the segment list.
		// Every pass through the format starts from segment 0, so that literal
		// text before the first field is repeated when the format is reused.
		var startSeg, endSeg int
		if fieldIdx > 0 {
			startSeg = fields[fieldIdx]
		}

		// Find the end of this field's segment range (up to but not including next field or end).
		fldSegIdx := fields[fieldIdx]
		if fieldIdx+1 < len(fields) {
			endSeg = fields[fieldIdx+1]
		} else {
			endSeg = len(segments)
		}

		// Output literal segments before the field.
		for s := startSeg; s < fldSegIdx; s++ {
			result.WriteString(segments[s].text)
		}

		// Format the value using this field.
		seg := segments[fldSegIdx]
		v := values[valIdx]

		sv, isStr := v.(string)
		if isStr != seg.isStr {
			return result.String(), false
		}
		if isStr {
			result.WriteString(FormatString(seg.text, sv))
		} else {
			nv := valueToFloat(v)
			result.WriteString(FormatNumber(seg.text, nv))
		}

		// Output literal segments after the field (up to endSeg).
		for s := fldSegIdx + 1; s < endSeg; s++ {
			result.WriteString(segments[s].text)
		}

		valIdx++
		fieldIdx++

		// If we've used all fields, cycle.
		if fieldIdx >= len(fields) && valIdx < len(values) {
			fieldIdx = 0
		}
	}

	return result.String(), true
}

// parseNumericField extracts a numeric format field starting at position *pos in the
// format string, advancing *pos past the field. Returns the field string.
func parseNumericField(format string, pos *int) string {
	i := *pos
	var field strings.Builder

	// Handle leading sign: +
	if i < len(format) && format[i] == '+' {
		field.WriteByte('+')
		i++
	}

	// Handle $$ (floating dollar sign).
	if i+1 < len(format) && format[i] == '$' && format[i+1] == '$' {
		field.WriteString("$$")
		i += 2
	}

	// Handle ** (asterisk fill) and **$ (asterisk fill with floating dollar).
	if i+1 < len(format) && format[i] == '*' && format[i+1] == '*' {
		field.WriteString("**")
		i += 2
		if i < len(format) && format[i] == '$' {
			field.WriteByte('$')
			i++
		}
	}

	// Collect # and , before decimal point.
	hasHash := false
	for i < len(format) && (format[i] == '#' || format[i] == ',') {
		field.WriteByte(format[i])
		if format[i] == '#' {
			hasHash = true
		}
		i++
	}

	// Decimal point and fractional digits.
	if i < len(format) && format[i] == '.' {
		field.WriteByte('.')
		i++
		for i < len(format) && format[i] == '#' {
			field.WriteByte('#')
			hasHash = true
			i++
		}
	}

	// Scientific notation: ^^^^
	if i+3 < len(format) && format[i] == '^' && format[i+1] == '^' && format[i+2] == '^' && format[i+3] == '^' {
		field.WriteString("^^^^")
		i += 4
		if i < len(format) && format[i] == '^' {
			field.WriteByte('^')
			i++
		}
		hasHash = true // allow scientific notation fields
	}

	// Trailing sign: + or -. After a leading + it belongs to the next field.
	if !strings.HasPrefix(field.String(), "+") && i < len(format) && (format[i] == '+' || format[i] == '-') {
		// Only append if the field has content (to avoid consuming a standalone + or -).
		if field.Len() > 0 {
			field.WriteByte(format[i])
			i++
		}
	}

	if !hasHash && !strings.Contains(field.String(), "**") && !strings.Contains(field.String(), "$$") {
		// Not a valid numeric field. Restore position.
		return ""
	}

	*pos = i
	return field.String()
}

// isNumericField returns true if the field string contains numeric format characters.
func isNumericField(field string) bool {
	for _, ch := range field {
		switch ch {
		case '#', '.', ',', '+', '-', '$', '*', '^':
			return true
		}
	}
	return false
}

// FormatNumber formats a single number according to a PRINT USING numeric format field.
// If the number overflows the format field, the result is prefixed with %.
func FormatNumber(format string, value float64) string {
	if len(format) == 0 {
		return fmt.Sprintf("%g", value)
	}

	// Parse the format field to extract components.
	i := 0

	// Leading sign.
	leadingPlus := false
	if i < len(format) && format[i] == '+' {
		leadingPlus = true
		i++
	}

	// Floating dollar.
	floatingDollar := false
	if i+1 < len(format) && format[i] == '$' && format[i+1] == '$' {
		floatingDollar = true
		i += 2
	}

	// Asterisk fill.
	asteriskFill := false
	asteriskDollar := false
	if i+1 < len(format) && format[i] == '*' && format[i+1] == '*' {
		asteriskFill = true
		i += 2
		if i < len(format) && format[i] == '$' {
			asteriskDollar = true
			i++
		}
	}

	// Count integer # and commas.
	intDigits := 0
	commas := 0
	for i < len(format) && (format[i] == '#' || format[i] == ',') {
		if format[i] == '#' {
			intDigits++
		} else {
			commas++
		}
		i++
	}

	// Decimal point and fractional digits.
	decDigits := 0
	hasDecimal := false
	if i < len(format) && format[i] == '.' {
		hasDecimal = true
		i++
		for i < len(format) && format[i] == '#' {
			decDigits++
			i++
		}
	}

	// Scientific notation.
	scientific, expDigits := false, 2
	if i+3 < len(format) && format[i] == '^' && format[i+1] == '^' && format[i+2] == '^' && format[i+3] == '^' {
		scientific = true
		i += 4
		if i < len(format) && format[i] == '^' {
			expDigits = 3
			i++
		}
	}

	// Trailing sign.
	trailingPlus := false
	trailingMinus := false
	if i < len(format) {
		if format[i] == '+' {
			trailingPlus = true
		} else if format[i] == '-' {
			trailingMinus = true
		}
	}

	negative := value < 0
	absVal := math.Abs(value)

	// The floating dollar and ** each contribute digit positions.
	// $$ provides one digit position (the second $ is replaced by the value).
	// ** provides two digit positions.
	// **$ provides two digit positions (from **) plus the dollar sign.
	totalIntDigits := intDigits
	if floatingDollar {
		totalIntDigits++ // One extra digit position from $$.
	}
	if asteriskFill {
		totalIntDigits += 2 // Two extra digit positions from **.
	}

	if scientific {
		return formatScientific(absVal, negative, totalIntDigits+commas, decDigits, expDigits, hasDecimal,
			leadingPlus, trailingPlus, trailingMinus, floatingDollar, asteriskFill, asteriskDollar)
	}

	// Round the value to the specified decimal places.
	var numStr string
	mantissa, power, _ := strings.Cut(strconv.FormatFloat(absVal, 'e', 15, 64), "e")
	exp, _ := strconv.Atoi(power)
	if exp+1+decDigits > 16 {
		// A DOUBLE has 16 digits. Zeros follow them.
		all := strings.Repeat("0", max(-exp, 0)) + strings.Replace(mantissa, ".", "", 1)
		point := max(exp, 0) + 1
		all += strings.Repeat("0", max(point+decDigits-len(all), 0))
		numStr = all[:point] + "." + all[point:point+decDigits]
	} else {
		factor := math.Pow(10, float64(decDigits))
		numStr = strconv.FormatFloat(math.Round(absVal*factor)/factor, 'f', decDigits, 64)
	}

	// Split into integer and decimal parts.
	intPart := numStr
	decPart := ""
	if dotIdx := strings.Index(numStr, "."); dotIdx >= 0 {
		intPart = numStr[:dotIdx]
		decPart = numStr[dotIdx+1:]
	}

	// Apply thousands separator if requested.
	if commas > 0 && len(intPart) > 3 {
		intPart = addThousandsSep(intPart)
	}

	// Build the digit portion.
	var digitStr string
	if hasDecimal {
		digitStr = intPart + "." + decPart
	} else {
		digitStr = intPart
	}

	// Calculate the total field width for the numeric portion.
	// The field width is determined by the total # positions, decimal point, and commas.
	fieldWidth := totalIntDigits + commas
	if hasDecimal {
		fieldWidth += 1 + decDigits // dot + fractional digits
	}

	// Determine the sign character.
	signChar := ""
	if leadingPlus {
		if negative {
			signChar = "-"
		} else {
			signChar = "+"
		}
	} else if trailingPlus || trailingMinus {
		// Sign goes at end; we still need space in the integer part.
	} else {
		// Default: negative numbers get a "-" that takes space from the field.
		if negative {
			signChar = "-"
		}
	}

	// Without a sign field, the minus sign takes one position of the field.
	signWidth := 0
	if negative && !leadingPlus && !trailingPlus && !trailingMinus {
		signWidth = 1
	}

	// The zero before the decimal point is dropped when there is no room for it.
	if len(digitStr)+signWidth > fieldWidth && intPart == "0" && decDigits > 0 {
		digitStr = "." + decPart
	}

	// Check for overflow: the digit string and the sign must fit in fieldWidth.
	overflow := false
	if len(digitStr)+signWidth > fieldWidth {
		overflow = true
	}

	// Pad or fill the result.
	var result strings.Builder

	if overflow {
		result.WriteByte('%')
		// Show the number as best we can.
		if signChar != "" && !trailingPlus && !trailingMinus {
			result.WriteString(signChar)
		}
		if floatingDollar || asteriskDollar {
			result.WriteByte('$')
		}
		result.WriteString(digitStr)
		if trailingPlus {
			if negative {
				result.WriteByte('-')
			} else {
				result.WriteByte('+')
			}
		} else if trailingMinus {
			if negative {
				result.WriteByte('-')
			} else {
				result.WriteByte(' ')
			}
		}
		return result.String()
	}

	// Calculate padding.
	padLen := fieldWidth - len(digitStr) - signWidth

	// Build the leading portion.
	if leadingPlus || (!trailingPlus && !trailingMinus && negative) {
		// Sign is part of the leading area.
		if asteriskFill {
			// Fill with asterisks, then sign, then dollar if applicable.
			if padLen > 0 {
				result.WriteString(strings.Repeat("*", padLen))
			}
			result.WriteString(signChar)
			if asteriskDollar {
				result.WriteByte('$')
			}
		} else if floatingDollar {
			if padLen > 0 {
				result.WriteString(strings.Repeat(" ", padLen))
			}
			result.WriteString(signChar)
			result.WriteByte('$')
		} else {
			if padLen > 0 {
				result.WriteString(strings.Repeat(" ", padLen))
			}
			result.WriteString(signChar)
		}
	} else {
		// No leading sign (or trailing sign handles it).
		if asteriskFill {
			if asteriskDollar {
				if padLen > 0 {
					result.WriteString(strings.Repeat("*", padLen))
				}
				result.WriteByte('$')
			} else {
				if padLen > 0 {
					result.WriteString(strings.Repeat("*", padLen))
				}
			}
		} else if floatingDollar {
			if padLen > 0 {
				result.WriteString(strings.Repeat(" ", padLen))
			}
			result.WriteByte('$')
		} else {
			if padLen > 0 {
				result.WriteString(strings.Repeat(" ", padLen))
			}
		}
	}

	result.WriteString(digitStr)

	// Trailing sign.
	if trailingPlus {
		if negative {
			result.WriteByte('-')
		} else {
			result.WriteByte('+')
		}
	} else if trailingMinus {
		if negative {
			result.WriteByte('-')
		} else {
			result.WriteByte(' ')
		}
	}

	return result.String()
}

// formatScientific formats a number in scientific notation for PRINT USING with ^^^^.
// Without a sign character in the format, the first digit position is for the sign.
func formatScientific(absVal float64, negative bool, intDigits, decDigits, expDigits int,
	hasDecimal, leadingPlus, trailingPlus, trailingMinus, floatingDollar, asteriskFill, asteriskDollar bool) string {

	width := intDigits
	if hasDecimal {
		width += 1 + decDigits
	}
	// digits is the number of digits before the decimal point.
	digits := intDigits
	if !leadingPlus && !trailingPlus && !trailingMinus && digits > 0 {
		digits--
	}
	if digits+decDigits == 0 {
		digits = 1
	}

	// Let strconv round to all digits of the field: d.ddde±dd.
	mantissa, power, _ := strings.Cut(strconv.FormatFloat(absVal, 'e', digits+decDigits-1, 64), "e")
	mantissa = strings.Replace(mantissa, ".", "", 1)
	exp, _ := strconv.Atoi(power)
	if absVal != 0 {
		exp -= digits - 1
	}
	text := strings.TrimLeft(mantissa[:digits], "0")
	if text == "" {
		text = "0"
	}
	if hasDecimal {
		text += "." + mantissa[digits:]
	}

	sign := ""
	if leadingPlus {
		sign = "+"
		width++
	}
	if negative && !trailingPlus && !trailingMinus {
		sign = "-"
	}
	// The zero before the decimal point is dropped when there is no room for it.
	if len(sign)+len(text) > width && decDigits > 0 {
		text = strings.TrimPrefix(text, "0")
	}

	var result strings.Builder
	if len(sign)+len(text) > width {
		result.WriteByte('%')
	}
	fill := Spc(width - len(sign) - len(text))
	if asteriskFill {
		fill = strings.ReplaceAll(fill, " ", "*")
	}
	result.WriteString(fill)
	result.WriteString(sign)
	if floatingDollar || asteriskDollar {
		result.WriteByte('$')
	}
	fmt.Fprintf(&result, "%sE%+0*d", text, expDigits+1, exp)

	switch {
	case (trailingPlus || trailingMinus) && negative:
		result.WriteByte('-')
	case trailingPlus:
		result.WriteByte('+')
	case trailingMinus:
		result.WriteByte(' ')
	}
	return result.String()
}

// addThousandsSep inserts commas as thousands separators into an integer string.
func addThousandsSep(s string) string {
	n := len(s)
	if n <= 3 {
		return s
	}
	var result strings.Builder
	firstGroup := n % 3
	if firstGroup == 0 {
		firstGroup = 3
	}
	result.WriteString(s[:firstGroup])
	for i := firstGroup; i < n; i += 3 {
		result.WriteByte(',')
		result.WriteString(s[i : i+3])
	}
	return result.String()
}

// FormatString formats a single string according to a PRINT USING string format field.
//
//	! = first character only
//	\ \ = fixed-width field (width = number of chars between backslashes + 2)
//	& = full string
func FormatString(format string, value string) string {
	if len(format) == 0 {
		return value
	}

	switch {
	case format == "!":
		if len(value) > 0 {
			return string([]byte{value[0]})
		}
		return " "

	case format == "&":
		return value

	case format[0] == '\\' && format[len(format)-1] == '\\':
		// Width = len(format): the two backslashes plus the spaces between them.
		width := len(format)
		if len(value) >= width {
			return value[:width]
		}
		// Pad with trailing spaces.
		return value + strings.Repeat(" ", width-len(value))

	default:
		return value
	}
}

// Spc returns a string of n spaces.
func Spc(n int) string {
	if n < 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

// AnsiLocate returns the ANSI CSI escape sequence that moves the terminal
// cursor to the given row and column (both 1-based, matching BASIC's LOCATE).
// See Locate for the LOCATE statement.
func AnsiLocate(row, col int) string {
	return fmt.Sprintf("\033[%d;%dH", row, col)
}

// Locate implements the BASIC LOCATE statement. A value of -1 means that the
// argument was left out: that part of the cursor position does not change. A
// position outside of the screen is error 5.
func Locate(row, col int) {
	if row != -1 && (row < 1 || row > maxTextRow()) || col != -1 && (col < 1 || col > Out.width) {
		Raise(5)
	}
	if s := CurrentScreen; row > 0 && s.TextTop > 0 && (row < s.TextTop || row > s.TextBottom) && row != s.textRows() {
		Raise(5) // outside of VIEW PRINT only the last row is allowed
	}
	syncText()
	switch s := CurrentScreen; {
	case row > s.textRows() && s.TextTop == 0: // WIDTH 80,50: the whole terminal is the screen
		resetTextWindow()
	case row > 0: // else the cursor can be below the BASIC screen
		limitTerminal()
	}
	Out.wrap = false
	switch {
	case row >= 0 && col >= 0:
		writeScreen(AnsiLocate(row, col))
	case col >= 0:
		writeScreen(fmt.Sprintf("\033[%dG", col))
	case row >= 0:
		writeScreen(fmt.Sprintf("\033[%dd", row))
	}
	if col >= 0 {
		Out.ResetColumn(col - 1)
	}
	if row >= 0 {
		Out.row = max(row-1, 0)
	}
}

// AnsiCls returns the ANSI escape sequence that clears the terminal screen
// and moves the cursor to the top-left corner (home position).
func AnsiCls() string {
	return "\033[2J\033[H"
}

// Cls implements the BASIC CLS statement.
//
//	CLS (mode -1)     — clear the graphics viewport if VIEW is active, else the text
//	                    window if VIEW PRINT is active, else everything
//	CLS 0             — clear everything (graphics framebuffer + text)
//	CLS 1             — clear the graphics viewport (without VIEW: the framebuffer)
//	CLS 2             — clear text viewport area of the graphics framebuffer
//
// In text mode (SCREEN 0), CLS sends ANSI clear. In graphics modes,
// CLS clears the appropriate portion of the framebuffer and/or text buffer
// directly.
//
// Except for CLS 2, the last graphics point moves to the centre of the viewport.
func Cls(mode int) {
	if mode > 2 {
		Raise(5)
	}
	syncText()
	s := CurrentScreen
	if mode < 0 && !s.ViewportActive {
		mode = 0
		if s.TextTop > 0 {
			mode = 2
			s.centreLastPoint()
		}
	}
	if s.Framebuffer != nil {
		if mode != 2 {
			s.DrawColor, s.DrawAngle, s.DrawScale = s.FgColor, 0, 4
		}
		switch mode {
		case -1:
			// Text is part of the framebuffer, so this clears it in the viewport too.
			clearViewport()
			s.centreLastPoint()
			if tb := TextBuf.Load(); tb != nil {
				tb.SetCursor(max(s.TextTop, 1)-1, 0)
			}
			cursorHome()
		case 0:
			// Clear entire framebuffer.
			ClearScreen()
			s.centreLastPoint()
			// Also clear the text buffer directly (no ANSI pipe).
			if tb := TextBuf.Load(); tb != nil {
				tb.Clear()
			}
			cursorHome()
		case 1:
			// Clear graphics only.
			clearViewport()
			s.centreLastPoint()
		case 2:
			// Clear the text viewport region.
			// VIEW PRINT top TO bottom defines text rows (1-based).
			top := s.TextTop
			bottom := s.TextBottom
			if top == 0 && bottom == 0 {
				top = 1
				bottom = s.textRows()
			}
			charH := s.Height / s.textRows()
			py1 := (top - 1) * charH
			py2 := bottom * charH
			if py2 > s.Height {
				py2 = s.Height
			}
			clearRows(py1, py2)
			if tb := TextBuf.Load(); tb != nil {
				tb.clearRegion()
			}
			if IsTextWriterActive() {
				writeScreen(AnsiLocate(top, 1))
				Out.ResetColumn(0)
				Out.row = top - 1
			}
		}
		return
	}
	if !IsTextWriterActive() {
		limitTerminal()
		clear := AnsiCls()
		if mode == 2 && s.TextTop > 0 {
			clear = ""
			for row := s.TextBottom; row >= s.TextTop; row-- {
				clear += AnsiLocate(row, 1) + "\033[2K"
			}
		} else if s.TextTop > 1 {
			clear += AnsiLocate(s.TextTop, 1)
		}
		writeScreen(clear)
	} else if tb := TextBuf.Load(); mode == 2 && s.TextTop > 0 {
		tb.clearRegion()
		tb.SetCursor(s.TextTop-1, 0)
	} else {
		tb.Clear()
	}
	cursorHome()
}

// cursorHome makes Out follow the cursor after CLS: it is in the first row of the
// text window.
func cursorHome() {
	Out.setScreen(Out.width)
	Out.row = max(CurrentScreen.TextTop, 1) - 1
}

// AnsiColor returns the ANSI SGR escape sequence for the given BASIC color codes.
//
// BASIC COLOR fg, bg uses a 16-color palette derived from CGA hardware:
//
//	0=black, 1=blue, 2=green, 3=cyan, 4=red, 5=magenta,
//	6=brown/dark yellow, 7=white/light gray, 8=dark gray, 9=light blue,
//	10=light green, 11=light cyan, 12=light red, 13=light magenta,
//	14=yellow, 15=bright white
//
// ANSI SGR foreground codes are 30-37 (normal) and 90-97 (bright). Background
// codes are foreground + 10. The mapping is not a simple offset because BASIC
// and ANSI order their colours differently — the switch tables in basicToAnsiFg
// and basicToAnsiBg encode the translation explicitly.
func AnsiColor(fg, bg int) string {
	fgCode := basicToAnsiFg(fg)
	bgCode := basicToAnsiBg(bg)
	return fmt.Sprintf("\033[%d;%dm", fgCode, bgCode)
}

// SetColor implements the BASIC COLOR statement. A value of -1 means that the
// argument was left out: that color does not change. It also sets the default
// colors of the graphics statements. In SCREEN 1 the arguments are the background
// color and the palette, and in SCREEN 7 to 10 the background is a color of PALETTE.
func SetColor(fg, bg int) {
	m := CurrentScreen.Mode
	if m == 2 || m == 1 && max(fg, bg) > 255 || m >= 7 && m != 11 && fg >= CurrentScreen.Colors ||
		(m == 7 || m == 8) && bg > 15 {
		Raise(5)
	}
	if m == 1 {
		setCGAColors(fg, bg)
		return
	}
	syncText()
	if m >= 7 && m <= 10 && bg >= 0 {
		// The background is the color of attribute 0, on the whole screen.
		PaletteRemap(0, bg)
		bg = -1
	}
	if textColored = textColored || fg >= 0 || bg >= 0; textColored && !IsTextWriterActive() && isTerminal(os.Stdout) {
		catchInterrupt()
	}
	switch {
	case CurrentScreen.Mode != 0 && IsTextWriterActive():
		// Not with ANSI codes: SCREEN 13 has 256 colors.
		TextBuf.Load().changeColor(fg, bg)
	case fg >= 0 && bg >= 0:
		writeScreen(AnsiColor(fg, bg))
	case fg >= 0:
		writeScreen(fmt.Sprintf("\033[%dm", basicToAnsiFg(fg)))
	case bg >= 0:
		writeScreen(fmt.Sprintf("\033[%dm", basicToAnsiBg(bg)))
	}
	SetGraphicsColor(fg, bg)
}

// textColored tells if COLOR has changed the text colors since the last SCREEN.
var textColored bool

// resetTextColors gives the text its default colors.
func resetTextColors() {
	if textColored {
		writeScreen("\033[0m")
		textColored = false
	}
}

// basicToAnsiFg converts a BASIC color code (0-15) to an ANSI foreground SGR code.
// The codes 16 to 31 are the same colors, blinking; they do not blink here.
func basicToAnsiFg(c int) int {
	if c >= 16 && c <= 31 {
		c -= 16
	}
	// BASIC color -> ANSI foreground code mapping.
	// BASIC colors 0-7 map to ANSI 30-37 (but reordered to match BASIC's scheme).
	// BASIC colors 8-15 map to ANSI 90-97 (bright variants).
	switch c {
	case 0:
		return 30 // black
	case 1:
		return 34 // blue
	case 2:
		return 32 // green
	case 3:
		return 36 // cyan
	case 4:
		return 31 // red
	case 5:
		return 35 // magenta
	case 6:
		return 33 // brown/dark yellow
	case 7:
		return 37 // white/light gray
	case 8:
		return 90 // dark gray (bright black)
	case 9:
		return 94 // light blue
	case 10:
		return 92 // light green
	case 11:
		return 96 // light cyan
	case 12:
		return 91 // light red
	case 13:
		return 95 // light magenta
	case 14:
		return 93 // yellow (bright dark yellow)
	case 15:
		return 97 // bright white
	default:
		return 37 // default to white
	}
}

// basicToAnsiBg converts a BASIC color code (0-15) to an ANSI background SGR code.
func basicToAnsiBg(c int) int {
	// Background codes are foreground codes + 10.
	switch c {
	case 0:
		return 40 // black
	case 1:
		return 44 // blue
	case 2:
		return 42 // green
	case 3:
		return 46 // cyan
	case 4:
		return 41 // red
	case 5:
		return 45 // magenta
	case 6:
		return 43 // brown/dark yellow
	case 7:
		return 47 // white/light gray
	case 8:
		return 100 // dark gray
	case 9:
		return 104 // light blue
	case 10:
		return 102 // light green
	case 11:
		return 106 // light cyan
	case 12:
		return 101 // light red
	case 13:
		return 105 // light magenta
	case 14:
		return 103 // yellow
	case 15:
		return 107 // bright white
	default:
		return 40 // default to black
	}
}

// valueToFloat converts an interface{} value to a float64 for PRINT USING.
func valueToFloat(v interface{}) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case int:
		return float64(val)
	case int8:
		return float64(val)
	case int16:
		return float64(val)
	case int32:
		return float64(val)
	case int64:
		return float64(val)
	case uint:
		return float64(val)
	case uint8:
		return float64(val)
	case uint16:
		return float64(val)
	case uint32:
		return float64(val)
	case uint64:
		return float64(val)
	default:
		// Try fmt.Sscanf as fallback.
		var f float64
		fmt.Sscanf(fmt.Sprintf("%v", v), "%g", &f)
		return f
	}
}
