// keyboard.go — INPUT$, and the checks of STRING$.

package runtime

import (
	"io"
	"math"
	"strings"
	"time"
)

// InputChars is INPUT$(n): it waits for n characters of the keyboard and does
// not show them. If the standard input is not a terminal, it reads from there; at
// the end the error is io.EOF (BASIC error 62).
func InputChars(n int) (string, error) {
	if n < 0 {
		return "", newError(5)
	}
	if IsGraphicsWindowOpen() {
		return waitKeys("", n), nil
	}
	// INPUT may have read ahead.
	ahead := ""
	if k := min(n, stdin.Buffered()); k > 0 {
		var err error
		if ahead, err = ReadChars(stdin, k); err != nil {
			return "", err
		}
	}
	if len(ahead) < n && openKeyboard() {
		defer RestoreTerminal()
		return waitKeys(ahead, n), nil
	}
	rest, err := ReadChars(stdin, n-len(ahead))
	return ahead + rest, err
}

// waitKeys adds the next keys to s until it has n characters.
func waitKeys(s string, n int) string {
	for len(s) < n {
		key := Inkey()
		if key == "" {
			time.Sleep(10 * time.Millisecond)
		}
		s += key
	}
	return s[:n]
}

// ReadChars reads exactly n characters from r. The error is io.EOF if there are
// fewer.
func ReadChars(r io.Reader, n int) (string, error) {
	if n < 0 {
		return "", newError(5)
	}
	// Not one buffer of n bytes: n can be much larger than the input.
	var b strings.Builder
	if _, err := io.CopyN(&b, r, int64(n)); err != nil {
		return "", err
	}
	return b.String(), nil
}

// FileInputChars is INPUT$(n, #num).
func (fm *FileManager) FileInputChars(n, num int) (string, error) {
	bf, err := fm.getFile(num)
	switch {
	case err != nil:
		return "", err
	case bf.Reader != nil:
		return ReadChars(bf.Reader, n)
	case bf.Mode == FileModeBinary:
		return ReadChars(bf.Handle, n)
	}
	return "", newError(54)
}

// CharByte returns the character with the number code, for STRING$(n, code). It
// raises "Illegal function call" if there is none.
func CharByte(code float64) byte {
	code = math.RoundToEven(code)
	if !(code >= 0 && code <= 255) {
		Raise(5)
	}
	return byte(code)
}
