package runtime

import (
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
)

// Every amount of money prints as it was typed, and the text is the same value.
func TestFormatAmounts(t *testing.T) {
	for cents := 1; cents <= 100000; cents++ {
		v := float64(cents) / 100
		s := FormatNumber16(v)
		if _, decimals, _ := strings.Cut(s, "."); len(decimals) > 2 {
			t.Fatalf("%d cents print as %q", cents, s)
		}
		if back, err := strconv.ParseFloat(s, 64); err != nil || back != v {
			t.Fatalf("%q reads back as %v, want %v (%v)", s, back, v, err)
		}
	}
}

func TestFormatShortest(t *testing.T) {
	x, y := 1.0, 3.0
	for _, tc := range []struct{ got, want string }{
		{FormatNumber7(float64(float32(.000986))), ".000986"},
		{FormatNumber7(float64(float32(x / y))), ".3333333"},
		{FormatNumber16(x / y), ".3333333333333333"},
		{FormatNumber16(2 * x / y), ".6666666666666666"},
		{FormatNumber16(1e16), "1D+16"},
	} {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestPrinterWidth(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int // 0: a file
		print func(p *Printer)
		want  string
		pos   int
	}{
		{"tab", 80, func(p *Printer) { p.Tab(85); p.Item("y") }, "    y", 6},
		{"tab in 40 columns", 40, func(p *Printer) { p.Tab(45); p.Item("y") }, "    y", 6},
		{"tab in a file", 0, func(p *Printer) { p.Tab(85); p.Item("y") }, strings.Repeat(" ", 84) + "y", 86},
		{"spc", 80, func(p *Printer) { p.Spc(82); p.Item("y") }, "  y", 4},
		{"last zone", 80, func(p *Printer) { p.Tab(57); p.Item("e"); p.Comma(); p.Item("f") },
			strings.Repeat(" ", 56) + "e\nf", 2},
		{"last zone in 40 columns", 40, func(p *Printer) { p.Tab(15); p.Item("b"); p.Comma(); p.Item("c") },
			strings.Repeat(" ", 14) + "b\nc", 2},
		{"zone in a file", 0, func(p *Printer) { p.Tab(57); p.Item("e"); p.Comma(); p.Item("f") },
			strings.Repeat(" ", 56) + "e" + strings.Repeat(" ", 13) + "f", 72},
		{"wrapped item", 80, func(p *Printer) { p.Item(strings.Repeat("x", 83)); p.Tab(6); p.Item("y") },
			strings.Repeat("x", 83) + "  y", 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			p := NewPrinter(&b, "\n")
			p.width = tc.width
			tc.print(p)
			if b.String() != tc.want || p.Pos() != tc.pos {
				t.Errorf("got %q, column %d, want %q, column %d", b.String(), p.Pos(), tc.want, tc.pos)
			}
		})
	}
}

func TestPrinterRow(t *testing.T) {
	p := NewScreenPrinter(io.Discard)
	p.Newline()
	p.Item(strings.Repeat("x", 85))
	if p.Row() != 3 || p.Pos() != 6 {
		t.Errorf("row %d, column %d, want 3 and 6", p.Row(), p.Pos())
	}
	p.Entered("ab", true)
	if p.Row() != 3 || p.Pos() != 8 {
		t.Errorf("after INPUT ;: row %d, column %d, want 3 and 8", p.Row(), p.Pos())
	}
	p.Entered("ab", false)
	if p.Row() != 4 || p.Pos() != 1 {
		t.Errorf("after INPUT: row %d, column %d, want 4 and 1", p.Row(), p.Pos())
	}
	for range 30 {
		p.Newline()
	}
	if p.Row() != screenRows-1 {
		t.Errorf("after scrolling: row %d, want %d", p.Row(), screenRows-1)
	}
}

func TestColorBlink(t *testing.T) {
	for c := 16; c < 32; c++ {
		if got, want := AnsiColor(c, 0), AnsiColor(c-16, 0); got != want {
			t.Errorf("AnsiColor(%d, 0) = %q, want %q", c, got, want)
		}
	}
}

func TestReadChars(t *testing.T) {
	r := strings.NewReader("abc")
	if s, err := ReadChars(r, 2); s != "ab" || err != nil {
		t.Errorf("got %q, %v, want ab", s, err)
	}
	if _, err := ReadChars(r, 2); !errors.Is(err, io.EOF) {
		t.Errorf("at the end: %v, want io.EOF", err)
	}
	if _, err := ReadChars(r, -1); ErrorCode(err) != 5 {
		t.Errorf("negative count: %v, want error 5", err)
	}
}

func TestCharByte(t *testing.T) {
	if CharByte(255) != 255 || CharByte(0) != 0 {
		t.Error("CharByte changes a valid code")
	}
	for _, code := range []float64{-1, 256, 1e300} {
		func() {
			defer func() {
				if e, ok := recover().(*BasicError); !ok || e.Code != 5 {
					t.Errorf("CharByte(%v): %v, want error 5", code, e)
				}
			}()
			CharByte(code)
		}()
	}
}

func TestFixVar(t *testing.T) {
	s, a, m := "abcdef", []string{"", "abcdef"}, [][]string{{"x"}, {"abcd"}}
	FixVar(&s, 3)
	FixVar(&a, 3)
	FixVar(&m, 3)
	if s != "abc" || a[0] != "   " || a[1] != "abc" || m[0][0] != "x  " || m[1][0] != "abc" {
		t.Errorf("got %q, %q, %q", s, a, m)
	}
}
