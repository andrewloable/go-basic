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
)

// stdin is the only buffered reader of the standard input: a second one would
// lose the lines that the first one has read ahead.
var stdin = bufio.NewReader(os.Stdin)

// setStdin replaces the source of ReadLine in tests.
func setStdin(r io.Reader) { stdin = bufio.NewReader(r) }

// ReadLine reads one line without its line end, from the graphics window if it
// is open and from the standard input otherwise. The last line may have no line
// end. After it, the error is io.EOF (BASIC error 62).
func ReadLine() (string, error) {
	if IsGraphicsWindowOpen() {
		return GraphicsReadLine(), nil
	}
	RestoreTerminal() // INKEY$ switches echo and line editing off
	line, err := stdin.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// InputPrompt prints the prompt and reads a whole line, for LINE INPUT.
func InputPrompt(prompt string) (string, error) {
	Out.Item(prompt)
	defer Out.ResetColumn(0) // after the Enter key
	return ReadLine()
}

// InputSplitLine reads the values of an INPUT statement from one line. vars are
// its variables, or the whole array for an array element; only their types are
// used. It asks again until the line has a valid value for each variable, so
// that the statement changes all its variables or none.
func InputSplitLine(prompt string, vars ...any) ([]string, error) {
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
		line, err := InputPrompt(prompt)
		if err != nil {
			return nil, err
		}
		if fields, ok := SplitInput(line, string(types)); ok {
			return fields, nil
		}
		fmt.Println("?Redo from start")
	}
}

// SplitInput splits a line at the commas that are not in quotes. types has a '$'
// or a '#' for each variable. It returns false when the number of fields is wrong
// or a number is not valid. Quotes around a string are
// removed, and the exponent letter D of a number becomes E.
func SplitInput(line, types string) ([]string, bool) {
	var fields []string
	quoted, start := false, 0
	for i := 0; i <= len(line); i++ {
		if i == len(line) || line[i] == ',' && !quoted {
			fields = append(fields, strings.TrimSpace(line[start:i]))
			start = i + 1
		} else if line[i] == '"' {
			quoted = !quoted
		}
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
		} else if strings.HasPrefix(f, `"`) {
			fields[i] = strings.TrimSuffix(f[1:], `"`)
		}
	}
	return fields, true
}

// isInputNumber reports whether s is a BASIC number. An empty field counts as 0.
func isInputNumber(s string) bool {
	s = strings.ToUpper(s)
	if s == "" || strings.HasPrefix(s, "&") {
		return true
	}
	if strings.Trim(s, "+-.0123456789ED") != "" {
		return false
	}
	_, err := strconv.ParseFloat(strings.Replace(s, "D", "E", 1), 64)
	return err == nil
}

// StoreInput stores a field of InputSplitLine in a variable. A number that does
// not fit into an integer variable is an Overflow error.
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
		*p = float32(Val(field))
	case *float64:
		*p = Val(field)
	}
	return nil
}
