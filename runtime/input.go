// input.go — INPUT and LINE INPUT from the keyboard.

package runtime

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

// stdin is the only buffered reader of the standard input: a second one would
// lose the lines that the first one has read ahead. INKEY$ takes its keys from it
// too.
var stdin = bufio.NewReader(stdinFile{})

// stdinFile reads from the current os.Stdin.
type stdinFile struct{}

func (stdinFile) Read(p []byte) (int, error) { return os.Stdin.Read(p) }

// setStdin replaces the source of readLine in tests.
func setStdin(r io.Reader) { stdin = bufio.NewReader(r) }

// readLine reads one line without its line end, from the graphics window if it
// is open and from the standard input otherwise. The last line may have no line
// end. After it, the error is io.EOF (BASIC error 62). With stay, the Enter key
// does not move the cursor of the graphics window.
func readLine(stay bool) (string, error) {
	if IsGraphicsWindowOpen() {
		return graphicsReadLine(!stay), nil
	}
	ahead, entered := typedAhead()
	RestoreTerminal() // INKEY$ switches echo and line editing off
	if entered {
		return keyLine(ahead), nil
	}
	line, err := stdin.ReadString('\n')
	line = ahead + line
	if err != nil && line == "" {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if isTerminal(os.Stdin) {
		line = keyLine(line)
	}
	return line, nil
}

// keyLine converts a line from the keyboard to code page 437, as keyChar does.
func keyLine(line string) string {
	if !utf8.ValidString(line) {
		return line // it is not UTF-8
	}
	var b strings.Builder
	for _, r := range line {
		b.WriteString(keyChar(string(r)))
	}
	return b.String()
}

// InputPrompt prints the prompt and reads a whole line, for LINE INPUT.
func InputPrompt(prompt string) (string, error) { return inputLine(prompt, false) }

// InputPromptStay is InputPrompt for LINE INPUT ; "prompt"; A$: the cursor stays
// on the line after the Enter key.
func InputPromptStay(prompt string) (string, error) { return inputLine(prompt, true) }

func inputLine(prompt string, stay bool) (string, error) {
	Out.Item(prompt)
	line, err := readLine(stay)
	Out.Entered(line, stay && err == nil)
	if stay && err == nil && !IsGraphicsWindowOpen() && isTerminal(os.Stdin) && isTerminal(os.Stdout) {
		// The terminal has shown the Enter key: go back up to the end of the text.
		fmt.Printf("\033[A\033[%dG", Out.Pos())
	}
	return line, err
}

// InputSplitLine reads the values of an INPUT statement from one line. vars are
// its variables, or the whole array for an array element; only their types are
// used. It asks again until the line has a valid value for each variable, so
// that the statement changes all its variables or none.
func InputSplitLine(prompt string, vars ...any) ([]string, error) {
	return inputFields(prompt, false, vars)
}

// InputSplitLineStay is InputSplitLine for INPUT ; "prompt"; A: the cursor stays
// on the line after the Enter key.
func InputSplitLineStay(prompt string, vars ...any) ([]string, error) {
	return inputFields(prompt, true, vars)
}

func inputFields(prompt string, stay bool, vars []any) ([]string, error) {
	types := make([]byte, len(vars))
	for i, v := range vars {
		types[i] = '#'
		t := reflect.TypeOf(v)
		for t.Kind() == reflect.Slice {
			t = t.Elem()
		}
		if t.Kind() == reflect.String {
			types[i] = '$'
		}
	}
	for {
		line, err := inputLine(prompt, stay)
		if err != nil {
			return nil, err
		}
		if fields, ok := SplitInput(line, string(types)); ok {
			return fields, nil
		}
		if stay {
			Out.Newline()
		}
		Out.Item("?Redo from start\n")
	}
}

// SplitInput splits a line at the commas that are not in quotes. types has a '$'
// or a '#' for each variable. It returns false when the number of fields is wrong,
// a number is not valid or text follows a quoted string. A quote counts only at
// the start of a field. Quotes around a string are
// removed, and the exponent letter D of a number becomes E.
func SplitInput(line, types string) ([]string, bool) {
	var fields []string
	for more := true; more; {
		var field, end string
		line = strings.TrimSpace(line)
		if len(fields) < len(types) && types[len(fields)] == '$' && strings.HasPrefix(line, `"`) {
			field, end, _ = strings.Cut(line[1:], `"`) // the last quote may be missing
			end, line, more = strings.Cut(end, ",")
			if strings.TrimSpace(end) != "" {
				return nil, false
			}
		} else {
			field, line, more = strings.Cut(line, ",")
			field = strings.TrimSpace(field)
		}
		fields = append(fields, field)
	}
	if len(fields) != len(types) {
		return nil, false
	}
	for i, f := range fields {
		if types[i] != '$' {
			if !isInputNumber(f) {
				return nil, false
			}
			if !strings.HasPrefix(f, "&") {
				fields[i] = strings.Replace(strings.ToUpper(f), "D", "E", 1) // for Val
			}
		}
	}
	return fields, true
}

// isInputNumber reports whether s is a BASIC number. An empty field counts as 0.
func isInputNumber(s string) bool {
	s = strings.ToUpper(s)
	if s == "" {
		return true
	}
	if radix, ok := strings.CutPrefix(s, "&"); ok {
		digits, base := strings.TrimPrefix(radix, "O"), 8
		if hex, ok := strings.CutPrefix(radix, "H"); ok {
			digits, base = hex, 16
		} else if bin, ok := strings.CutPrefix(radix, "B"); ok {
			digits, base = bin, 2
		}
		_, err := strconv.ParseUint(digits, base, 32)
		return err == nil
	}
	if strings.Trim(s, "+-.0123456789ED") != "" {
		return false
	}
	_, err := strconv.ParseFloat(strings.Replace(s, "D", "E", 1), 64)
	return err == nil
}

// StoreInput stores a field of InputSplitLine in a variable. A number that does
// not fit into the variable is an Overflow error.
func StoreInput[T string | int16 | int32 | float32 | float64](target *T, field string) error {
	switch p := any(target).(type) {
	case *string:
		*p = field
	case *int16:
		n, err := Cint(Val(field))
		if err != nil {
			return newError(6)
		}
		*p = n
	case *int32:
		n, err := Clng(Val(field))
		if err != nil {
			return newError(6)
		}
		*p = n
	case *float32:
		n := float32(Val(field))
		if n-n != 0 {
			return newError(6)
		}
		*p = n
	case *float64:
		n := Val(field)
		if n-n != 0 {
			return newError(6)
		}
		*p = n
	}
	return nil
}
