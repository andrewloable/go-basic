// input.go — INPUT and LINE INPUT from the keyboard.

package runtime

import (
	"bufio"
	"io"
	"os"
	"reflect"
	goruntime "runtime"
	"strconv"
	"strings"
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
// does not move the cursor of the screen.
func readLine(stay bool) (line string, err error) {
	switch {
	case IsGraphicsWindowOpen():
		line = graphicsReadLine(!stay)
	case openLine():
		defer keySignals(true)
		if isTerminal(os.Stdout) {
			return typedLine(Out, stay)
		}
		// PRINT writes to a file: show the keys on the terminal.
		screen := NewScreenPrinter(echoWriter{})
		screen.terminal = true
		if line, err = typedLine(screen, stay); err != nil {
			return "", err
		}
	default:
		if line, err = stdin.ReadString('\n'); err != nil && line == "" {
			return "", err
		}
		line = strings.TrimRight(line, "\r\n")
	}
	Out.Entered(line, stay)
	return line, nil
}

// echoWriter writes to the terminal of the keyboard.
type echoWriter struct{}

func (echoWriter) Write(p []byte) (int, error) {
	if n, err := os.Stdin.Write(p); err == nil {
		return n, nil
	}
	name := "/dev/tty" // stdin was opened only for reading
	if goruntime.GOOS == "windows" {
		name = "CONOUT$"
	}
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return f.Write(p)
}

// typedLine reads a line from the keys of the terminal and shows it on screen.
func typedLine(screen *Printer, stay bool) (string, error) {
	var line []byte
	var widths []int // columns of each character: a Tab has up to 8
	lowEnd := -1     // the character at the end of the row under the text window
	for {
		switch key := keyChar(lineKey()); {
		case key == "" && terminalGone():
			return "", io.EOF
		case key == "\r" || key == "\n":
			if !stay {
				screen.write("\n")
			}
			return string(line), nil
		case (key == "\x04" || key == "\x1a" && goruntime.GOOS == "windows") && len(line) == 0: // Ctrl-D or Ctrl-Z
			return "", io.EOF
		case key == "\x08":
			if n := len(line) - 1; n >= 0 {
				if n == lowEnd && !screen.wrap { // go back to that row
					screen.row, screen.col = screen.rows-1, screen.width
					screen.put(AnsiLocate(screen.rows, 1))
				}
				screen.erase(widths[n])
				line, widths = line[:n], widths[:n]
			}
		case key != "" && (key[0] >= ' ' || key == "\t"): // no special keys
			before := screen.col
			screen.write(key)
			if screen.wrap && screen.low {
				lowEnd = len(line)
			}
			line, widths = append(line, key...), append(widths, (screen.col-before+screen.width)%screen.width)
		}
	}
}

// InputPrompt prints the prompt and reads a whole line, for LINE INPUT.
func InputPrompt(prompt string) (string, error) { return inputLine(prompt, false) }

// InputPromptStay is InputPrompt for LINE INPUT ; "prompt"; A$: the cursor stays
// on the line after the Enter key.
func InputPromptStay(prompt string) (string, error) { return inputLine(prompt, true) }

func inputLine(prompt string, stay bool) (string, error) {
	Out.Item(prompt)
	return readLine(stay)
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
		radix = strings.TrimRight(radix, "%&")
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
