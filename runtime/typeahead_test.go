//go:build linux || darwin

package runtime

import (
	"bufio"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// withTerminal runs f with a pseudo-terminal as stdin. keyboard types on it. f must
// end within 5 seconds.
func withTerminal(t *testing.T, f func(keyboard *os.File)) {
	t.Helper()
	keyboard, tty, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal: ", err)
	}
	old := os.Stdin
	os.Stdin = tty
	setStdin(stdinFile{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		f(keyboard)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the program still waits for keys")
		_, _ = keyboard.Write([]byte("\r\r\r\r\r\r\r\r")) // ends INPUT and INPUT$
		<-done
	}
	RestoreTerminal()
	os.Stdin = old
	setStdin(stdinFile{})
	tty.Close()
	keyboard.Close()
}

// keys returns the next n keys of INKEY$, or fewer if no more come.
func keys(n int) []string {
	var got []string
	for tries := 0; len(got) < n && tries < 200; tries++ {
		if k := Inkey(); k != "" {
			got = append(got, k)
		}
	}
	return got
}

// Text that is pasted or typed ahead comes with one read.
func TestPastedKeys(t *testing.T) {
	for _, tc := range []struct {
		name, typed string
		want        []string
	}{
		{"text", "hello", []string{"h", "e", "l", "l", "o"}},
		{"arrow", "\x1b[A", []string{"\x00\x48"}},
		{"arrows", "\x1b[A\x1b[Bx\x1bOC", []string{"\x00\x48", "\x00\x50", "x", "\x00\x4D"}},
		{"f10", "a\x1b[21~b", []string{"a", "\x00\x44", "b"}},
		{"unknown_sequence", "\x1b[1;5Zb", []string{"\x1b", "b"}},
		{"linux_console", "\x1b[[Ab", []string{"\x1b", "b"}},
		{"escape", "\x1b", []string{"\x1b"}},
		{"escape_then_text", "\x1bOK\x1b\x1b", []string{"\x1b", "O", "K", "\x1b", "\x1b"}},
		{"long", "123456789012", []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "1", "2"}},
		{"accents", "é€ñx", []string{"\x82", "?", "\xa4", "x"}},
		{"code_page_437", "\x82a", []string{"\x82", "a"}},
		{"enter_backspace", "\r\x7f\x03", []string{"\r", "\x08", "\x03"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withTerminal(t, func(keyboard *os.File) {
				Inkey() // starts the raw mode
				_, _ = keyboard.WriteString(tc.typed)
				if got := keys(len(tc.want) + 1); !slices.Equal(got, tc.want) {
					t.Errorf("got %q, want %q", got, tc.want)
				}
			})
		})
	}
}

func TestPastedInputChars(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		Inkey()
		_, _ = keyboard.WriteString("hello12")
		for _, want := range []string{"hello", "12"} {
			if got, err := InputChars(len(want)); got != want || err != nil {
				t.Errorf("INPUT$ = %q, %v, want %q", got, err, want)
			}
		}
	})
}

// INPUT and LINE INPUT get what INKEY$ has left.
func TestInputAfterInkey(t *testing.T) {
	for _, tc := range []struct{ name, first, later, want1, want2 string }{
		{"rest", "x42\r", "7\r", "42", "7"},
		{"two_lines", "x42\r43\r", "", "42", "43"},
		{"part", "x4", "2\r7\r", "42", "7"},
		{"backspace", "x45\x7f2\r7\r", "", "42", "7"},
		{"special_keys", "x\x1b[A4\x032\r7\r", "", "42", "7"},
		{"empty", "x\r7\r", "", "", "7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withTerminal(t, func(keyboard *os.File) {
				Inkey()
				_, _ = keyboard.WriteString(tc.first)
				if got := keys(1); !slices.Equal(got, []string{"x"}) {
					t.Errorf("INKEY$ = %q", got)
				}
				if tc.later != "" {
					time.AfterFunc(50*time.Millisecond, func() { _, _ = keyboard.WriteString(tc.later) })
				}
				for _, want := range []string{tc.want1, tc.want2} {
					if got, err := readLine(false); got != want || err != nil {
						t.Errorf("INPUT = %q, %v, want %q", got, err, want)
					}
				}
			})
		})
	}
}

// The terminal did not show the keys that INPUT finds in the buffer.
func TestTypedAheadIsShown(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		Inkey()
		_, _ = keyboard.WriteString("x42\r")
		keys(1)
		old := os.Stdout
		os.Stdout = os.Stdin
		_, _ = readLine(false)
		os.Stdout = old
		got, _ := bufio.NewReader(keyboard).ReadString('\n')
		if got != "42\r\n" {
			t.Errorf("the terminal shows %q", got)
		}
	})
}

// SHELL after INKEY$ gives the command a normal terminal, and INKEY$ works again
// after it. SLEEP waits for a key.
func TestShellAndSleepAfterInkey(t *testing.T) {
	state := t.TempDir() + "/state"
	withTerminal(t, func(keyboard *os.File) {
		Inkey()
		if err := ShellStatement("stty -a > " + state); err != nil {
			t.Error(err)
		}
		data, _ := os.ReadFile(state)
		if s := " " + strings.Join(strings.Fields(string(data)), " ") + " "; !strings.Contains(s, " icanon ") || !strings.Contains(s, " echo ") {
			t.Errorf("the terminal of the command: %s", s)
		}
		_, _ = keyboard.WriteString("a")
		if got := keys(1); !slices.Equal(got, []string{"a"}) {
			t.Errorf("INKEY$ after SHELL = %q", got)
		}
		begin := time.Now()
		time.AfterFunc(300*time.Millisecond, func() { _, _ = keyboard.WriteString("b") })
		SleepKey()
		if d := time.Since(begin); d < 200*time.Millisecond {
			t.Errorf("SLEEP waited only %v", d)
		}
	})
}

// Text on a terminal: the pictures of the control characters, the characters that move
// the cursor, whole items at the end of the line, and VIEW PRINT.
func TestTerminalOutput(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		old, oldOut := os.Stdout, Out
		defer func() { os.Stdout, Out = old, oldOut }()
		os.Stdout = os.Stdin
		for name, tc := range map[string]struct {
			print func()
			want  string
		}{
			"glyphs":  {func() { Out.Item("A\x03\x18\x1b[\x82") }, "A♥↑←[é"},
			"utf-8":   {func() { Out.Item("é\x04") }, "é♦"},
			"cursor":  {func() { Out.Item("A\x1cB\x1d\x1fC\x0b") }, "A\x1b[CB\x1b[D\x1b[BC\x1b[1;1H"},
			"clear":   {func() { Out.Item("A\x0cB"); EndProgram(true) }, "A\x1b7\x1b[1;24r\x1b8" + AnsiCls() + "B\x1b7\x1b[r\x1b8"},
			"up":      {func() { Out.Item("\x1dA"); Out.Newline(); Out.Item("\x1eB\tC") }, "A\r\n\x1b[AB\tC"},
			"wrap":    {func() { Out.Item(strings.Repeat("x", 78)); Out.Item("abc") }, strings.Repeat("x", 78) + "\r\nabc"},
			"no wrap": {func() { Out.Item(strings.Repeat("x", 77)); Out.Item("abc") }, strings.Repeat("x", 77) + "abc\r\n"},
			"80":      {func() { Out.Item(strings.Repeat("x", 80)); Out.Item("abc") }, strings.Repeat("x", 80) + "\r\nabc"},
			"81":      {func() { Out.Item(strings.Repeat("x", 81)) }, strings.Repeat("x", 80) + "\r\nx"},
			"80 in the last row": {func() { ViewPrint(3, 3); Out.Item(strings.Repeat("x", 80)); EndProgram(true) },
				"\x1b[3;3r\x1b[3;1H" + strings.Repeat("x", 80) + "\x1b7\x1b[r\x1b8"},
			"screen 0": {func() { ViewPrint(3, 5); ScreenMode(0); Out.Item("t") }, "\x1b[3;5r\x1b[3;1H\x1b7\x1b[r\x1b8t"},
			"cls 0": {func() { ViewPrint(3, 5); Cls(0); Out.Item("t"); EndProgram(true) },
				"\x1b[3;5r\x1b[3;1H" + AnsiCls() + "\x1b[3;1Ht\x1b7\x1b[r\x1b8"},
			"rows": {func() {
				Cls(-1)
				Out.Item("t")
				ShowCursor(false)
				SetColor(14, 1)
				Locate(2, 3)
				EndProgram(true)
			},
				"\x1b7\x1b[1;24r\x1b8" + AnsiCls() + "t\x1b[?25l\x1b[93;44m\x1b[2;3H\x1b7\x1b[r\x1b8\x1b[0m\x1b[?25h"},
			"view reset": {func() { ViewPrint(3, 5); ViewPrintReset(); EndProgram(true) },
				"\x1b[3;5r\x1b[3;1H\x1b7\x1b[r\x1b8\x1b7\x1b[1;24r\x1b8\x1b7\x1b[r\x1b8"},
			"error": {func() { ViewPrint(3, 5); defer func() { recover(); resetTerminal() }(); Raise(5) }, "\x1b[3;5r\x1b[3;1H\x1b7\x1b[r\x1b8"},
			"view": {func() { ViewPrint(3, 5); Cls(-1); Out.Item("t"); EndProgram(true) },
				"\x1b[3;5r\x1b[3;1H\x1b[5;1H\x1b[2K\x1b[4;1H\x1b[2K\x1b[3;1H\x1b[2Kt\x1b7\x1b[r\x1b8"},
		} {
			ScreenMode(0)
			Out = NewScreenPrinter(nil)
			tc.print()
			CurrentScreen.TextTop, CurrentScreen.TextBottom = 0, 0
			_, _ = os.Stdout.WriteString("|")
			got, _ := bufio.NewReader(keyboard).ReadString('|')
			if got != tc.want+"|" {
				t.Errorf("%s: %q, want %q", name, got, tc.want)
			}
		}
	})
}
