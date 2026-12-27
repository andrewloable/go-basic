//go:build linux || darwin

package runtime

import (
	"bufio"
	"io"
	"os"
	"os/exec"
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
		{"unknown_sequence", "\x1b[1;5Yb", []string{"b"}},
		{"linux_console", "\x1b[[Ab", []string{"\x00\x3b", "b"}},
		{"home_end", "\x1b[1~\x1b[4~\x1b[7~\x1b[8~\x1bOH\x1bOF", []string{"\x00\x47", "\x00\x4f", "\x00\x47", "\x00\x4f", "\x00\x47", "\x00\x4f"}},
		{"shift_ctrl", "\x1b[1;2A\x1b[5;5~\x1b[1;5D\x1b[1;2P\x1b[1;5P\x1b[24;5~\x1b[15;3~\x1b[Z", []string{"\x00\x48", "\x00\x84", "\x00\x73", "\x00\x54", "\x00\x5e", "\x00\x8a", "\x00\x6c", "\x00\x0f"}},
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
		{"erase_typed_ahead", "xbc", "\x7f\x7f42\r7\r", "42", "7"},
		{"arrow_in_input", "x4", "\x1b[D2\r7\r", "42", "7"},
		{"accent", "x", "\u00e9\r7\r", "\x82", "7"},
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
		begin = time.Now() // the b still waits: SLEEP needs a new key
		time.AfterFunc(300*time.Millisecond, func() { _, _ = keyboard.WriteString("c") })
		Sleep(4)
		if d := time.Since(begin); d < 200*time.Millisecond || d > 2*time.Second {
			t.Errorf("SLEEP 4 waited %v", d)
		}
		if got := keys(2); !slices.Equal(got, []string{"b", "c"}) {
			t.Errorf("INKEY$ after SLEEP = %q", got)
		}
		begin = time.Now()
		Sleep(0.3)
		if d := time.Since(begin); d < 250*time.Millisecond {
			t.Errorf("SLEEP .3 waited only %v", d)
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
			"after row 25": {func() { Locate(25, 1); Out.Item("a"); Out.Newline(); Out.Item("b"); EndProgram(true) },
				"\x1b7\x1b[1;24r\x1b8\x1b[25;1Ha\x1b[24;1H\r\nb\x1b7\x1b[r\x1b8"},
			"full row 25": {func() { Locate(25, 1); Out.Item(strings.Repeat("x", 80)); Out.Item("b"); EndProgram(true) },
				"\x1b7\x1b[1;24r\x1b8\x1b[25;1H" + strings.Repeat("x", 80) + "\x1b[24;1H\r\nb\x1b7\x1b[r\x1b8"},
			"full row 25 and newline": {func() {
				Locate(25, 1)
				Out.Item(strings.Repeat("x", 80))
				Out.Newline()
				Out.Item("b")
				EndProgram(true)
			},
				"\x1b7\x1b[1;24r\x1b8\x1b[25;1H" + strings.Repeat("x", 80) + "\x1b[24;1H\r\nb\x1b7\x1b[r\x1b8"},
			"erase": {func() { Out.Item("a\tb"); Out.erase(1); Out.erase(7); Out.Item("c") }, "a\tb\b\x1b[1X" + strings.Repeat("\b", 7) + "\x1b[7Xc"},
			"erase to the top of the window": {func() {
				ViewPrint(3, 4)
				Out.erase(1)
				if Out.Row() != 3 || Out.Pos() != 80 {
					t.Error(Out.Row(), Out.Pos())
				}
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b[80G\x1b[1X\x1b7\x1b[r\x1b8"},
			"erase at the end of a row": {func() { Out.Item(strings.Repeat("x", 80)); Out.erase(1) }, strings.Repeat("x", 80) + "\r\n\x1b[A\x1b[80G\x1b[1X"},
			"erase in the full last row": {func() {
				ViewPrint(3, 4)
				Locate(4, 1)
				Out.Item(strings.Repeat("x", 80))
				Out.erase(1)
				Out.Item("y")
				Out.Item("z")
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b[4;1H" + strings.Repeat("x", 80) + "\x1b[80G\x1b[1Xy\r\nz\x1b7\x1b[r\x1b8"},
			"glyphs":  {func() { Out.Item("A\x03\x18\x1b[\x82") }, "A♥↑←[é"},
			"utf-8":   {func() { Out.Item("é\x04") }, "é♦"},
			"cursor":  {func() { Out.Item("A\x1cB\x1d\x1fC\x0b") }, "A\x1b[CB\x1b[D\x1b[BC\x1b[1;1H"},
			"clear":   {func() { Out.Item("A\x0cB"); EndProgram(true) }, "A\x1b7\x1b[1;24r\x1b8" + AnsiCls() + "B\x1b7\x1b[r\x1b8"},
			"up":      {func() { Out.Item("\x1dA"); Out.Newline(); Out.Item("\x1eB\tC") }, "A\r\n\x1b[AB\tC"},
			"wrap":    {func() { Out.Item(strings.Repeat("x", 78)); Out.Item("abc") }, strings.Repeat("x", 78) + "\r\nabc"},
			"no wrap": {func() { Out.Item(strings.Repeat("x", 77)); Out.Item("abc") }, strings.Repeat("x", 77) + "abc\r\n"},
			"80":      {func() { Out.Item(strings.Repeat("x", 80)); Out.Item("abc") }, strings.Repeat("x", 80) + "\r\nabc"},
			"81":      {func() { Out.Item(strings.Repeat("x", 81)) }, strings.Repeat("x", 80) + "\r\nx"},
			"80 in the last row": {func() { ViewPrint(3, 4); Locate(4, 1); Out.Item(strings.Repeat("x", 80)); EndProgram(true) },
				"\x1b[3;4r\x1b[3;1H\x1b[4;1H" + strings.Repeat("x", 80) + "\x1b7\x1b[r\x1b8"},
			"screen 0": {func() { ViewPrint(3, 5); ScreenMode(0); Out.Item("t") }, "\x1b[3;5r\x1b[3;1H\x1b7\x1b[r\x1b8t"},
			"cls 0": {func() { ViewPrint(3, 5); Cls(0); Out.Item("t"); EndProgram(true) },
				"\x1b[3;5r\x1b[3;1H" + AnsiCls() + "\x1b[3;1Ht\x1b7\x1b[r\x1b8"},
			"rows": {func() {
				Cls(-1)
				Out.Item("t")
				ShowCursor(0)
				SetColor(14, 1)
				Locate(2, 3)
				EndProgram(true)
			},
				"\x1b7\x1b[1;24r\x1b8" + AnsiCls() + "t\x1b[?25l\x1b[93;44m\x1b[2;3H\x1b7\x1b[r\x1b8\x1b[0m\x1b[?25h"},
			"view reset": {func() { ViewPrint(3, 5); ViewPrintReset(); EndProgram(true) },
				"\x1b[3;5r\x1b[3;1H\x1b7\x1b[r\x1b8\x1b7\x1b[1;24r\x1b8\x1b7\x1b[r\x1b8"},
			"error":  {func() { ViewPrint(3, 5); defer func() { recover(); resetTerminal() }(); Raise(5) }, "\x1b[3;5r\x1b[3;1H\x1b7\x1b[r\x1b8"},
			"column": {func() { Locate(-1, 5); Out.Item("t"); EndProgram(true) }, "\x1b[5Gt"},
			"row 47": {func() { Cls(-1); Locate(47, 1); Out.Item("t"); EndProgram(true) },
				"\x1b7\x1b[1;24r\x1b8" + AnsiCls() + "\x1b7\x1b[r\x1b8\x1b[47;1Ht"},
			"cursor and graphics": {func() { ShowCursor(0); ScreenMode(0) }, "\x1b[?25l\x1b[?25h"},
			"last row": {func() {
				ViewPrint(3, 4)
				Locate(4, 1)
				Out.Item(strings.Repeat("x", 80))
				Out.Item("Q")
				Out.Item(strings.Repeat("y", 90))
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b[4;1H" + strings.Repeat("x", 80) + "\r\nQ\r\n" + strings.Repeat("y", 80) + "\r\n" + strings.Repeat("y", 10) + "\x1b7\x1b[r\x1b8"},
			"one row": {func() { ViewPrint(3, 3); Out.Item("a"); Out.Newline(); Out.Item("b"); EndProgram(true) },
				"\x1b[1;2r\x1b[3;1Ha\r\x1b[2Kb\x1b7\x1b[r\x1b8"},
			"input in one row": {func() { ViewPrint(2, 2); Out.Entered("abc", false); Out.Item("b"); EndProgram(true) },
				"\x1b[r\x1b[2;1H\x1b[2;1H\x1b[2Kb\x1b7\x1b[r\x1b8"},
			"home": {func() {
				ViewPrint(3, 4)
				Out.Item("\x0b")
				if Out.Row() != 3 {
					t.Error(Out.Row())
				}
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b[3;1H\x1b7\x1b[r\x1b8"},
			"view after a full row": {func() {
				ViewPrint(3, 4)
				Locate(4, 1)
				Out.Item(strings.Repeat("x", 80))
				ViewPrint(5, 6)
				Out.Item("a")
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b[4;1H" + strings.Repeat("x", 80) + "\x1b[5;6r\x1b[5;1Ha\x1b7\x1b[r\x1b8"},
			"input after a full row": {func() {
				ViewPrint(3, 4)
				Locate(4, 1)
				Out.Item(strings.Repeat("x", 80))
				Out.Entered("abc", false)
				Out.Item("a")
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b[4;1H" + strings.Repeat("x", 80) + "a\x1b7\x1b[r\x1b8"},
			"locate after a full row": {func() {
				ViewPrint(3, 4)
				Locate(4, 1)
				Out.Item(strings.Repeat("x", 80))
				Locate(4, 1)
				Out.Item("\ta")
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b[4;1H" + strings.Repeat("x", 80) + "\x1b[4;1H\ta\x1b7\x1b[r\x1b8"},
			"picture after a full row": {func() { ViewPrint(3, 4); Locate(4, 1); Out.Item(strings.Repeat("x", 80) + "\a\x01"); EndProgram(true) },
				"\x1b[3;4r\x1b[3;1H\x1b[4;1H" + strings.Repeat("x", 80) + "\a\r\n☺\x1b7\x1b[r\x1b8"},
			"full row 50": {func() { Locate(50, 1); Out.Item(strings.Repeat("x", 80)) }, "\x1b[50;1H" + strings.Repeat("x", 80)},
			"up in the first row": {func() {
				ViewPrint(3, 4)
				Out.Item("\x1e\x1d")
				if Out.Row() != 3 {
					t.Error(Out.Row())
				}
				EndProgram(true)
			},
				"\x1b[3;4r\x1b[3;1H\x1b7\x1b[r\x1b8"},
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

// A line that starts in row 25 continues in row 24, and Backspace goes back.
func TestEraseToRow25(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		old, oldOut := os.Stdout, Out
		defer func() { os.Stdout, Out = old, oldOut; ScreenMode(0) }()
		ScreenMode(0)
		Out = NewScreenPrinter(nil)
		os.Stdout = os.Stdin
		Locate(25, 79)
		Inkey()
		_, _ = keyboard.WriteString("abcd\x7f\x7f\x7f\r")
		got, err := readLine(true)
		row, col := Out.Row(), Out.Pos()
		EndProgram(true)
		_, _ = os.Stdout.WriteString("|")
		shown, _ := bufio.NewReader(keyboard).ReadString('|')
		if got != "a" || err != nil || row != 25 || col != 80 {
			t.Errorf("%q, %v, row %d, column %d", got, err, row, col)
		}
		if want := "\x1b[25;79Hab\x1b[24;1H\r\ncd\b\x1b[1X\b\x1b[1X\x1b[25;1H\x1b[80G\x1b[1X"; !strings.Contains(shown, want) {
			t.Errorf("got %q, want %q", shown, want)
		}
	})
}

// Keys between two statements are not shown, and Enter stays CHR$(13).
func TestKeysBetweenStatements(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		_, _ = keyboard.WriteString("a")
		if got, _ := InputChars(1); got != "a" {
			t.Errorf("INPUT$ = %q", got)
		}
		_, _ = keyboard.WriteString("b\r|")
		if got, _ := InputChars(3); got != "b\r|" {
			t.Errorf("INPUT$ = %q", got)
		}
		_, _ = os.Stdin.WriteString("|")
		if shown, _ := bufio.NewReader(keyboard).ReadString('|'); shown != "|" && shown != "a|" {
			t.Errorf("the terminal shows %q", shown)
		}
	})
}

func TestKeyboardFile(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		fm := NewFileManager()
		if err := fm.openDevice(1, "KYBD", FileModeInput); err != nil {
			t.Fatal(err)
		}
		Inkey()
		_, _ = keyboard.WriteString("xy")
		if got, err := fm.FileInputChars(1, 1); got != "x" || err != nil {
			t.Errorf("INPUT$(1, #1) = %q, %v", got, err)
		}
		k := &keyboardReader{rest: "abc"}
		p := make([]byte, 2)
		if n, _ := k.Read(p); n != 2 || k.rest != "c" {
			t.Errorf("%d bytes, rest %q", n, k.rest)
		}
	})
}

// Ctrl-D ends the input, and so does a closed terminal. PRINT to a file: the
// terminal still shows the keys, and a Tab is erased as a whole.
func TestTypedLine(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		Inkey()
		_, _ = keyboard.WriteString("\x1aa\x04\t\x7fb\r\x04")
		if got, err := readLine(false); got != "ab" || err != nil {
			t.Errorf("INPUT = %q, %v", got, err)
		}
		if _, err := readLine(false); err != io.EOF {
			t.Errorf("Ctrl-D: %v", err)
		}
		shown, _ := bufio.NewReader(keyboard).ReadString('\n')
		if want := "a\t" + strings.Repeat("\b", 7) + "\x1b[7Xb\r\n"; shown != want {
			t.Errorf("the terminal shows %q, want %q", shown, want)
		}
		begin := time.Now()
		Sleep(-1)
		if time.Since(begin) > time.Second {
			t.Error("SLEEP -1 waits")
		}
		keyboard.Close()
		if _, err := readLine(false); err != io.EOF {
			t.Errorf("closed terminal: %v", err)
		}
		if _, err := InputChars(1); err == nil {
			t.Error("INPUT$ of a closed terminal gives no error")
		}
	})
}

// After INKEY$, Ctrl-C and Ctrl-Z are keys, but Ctrl-\ still ends the program.
func TestKeysOfSignals(t *testing.T) {
	withTerminal(t, func(keyboard *os.File) {
		check := func(statement string, isKey bool) {
			cmd := exec.Command("stty", "-a")
			cmd.Stdin = os.Stdin
			out, err := cmd.Output()
			s := " " + strings.Join(strings.Fields(strings.ReplaceAll(string(out), ";", " ;")), " ")
			if err != nil || !strings.Contains(s, " isig") || !strings.Contains(s, "quit = ^\\ ;") || strings.Contains(s, "intr = <undef>") != isKey || strings.Contains(s, "susp = <undef>") != isKey {
				t.Errorf("after %s: %v, %s", statement, err, s)
			}
		}
		Inkey()
		check("INKEY$", true)
		Sleep(0.01)
		openLine()
		check("INPUT", false)
	})
}
