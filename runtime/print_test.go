package runtime

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// printLine is PRINT #num with one string.
func printLine(fm *FileManager, num int, s string) error {
	p, err := fm.Printer(num)
	if err != nil {
		return err
	}
	p.Item(s)
	p.Newline()
	return p.Flush()
}

func TestFormatNumber7(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", 0.5: ".5", -0.5: "-.5", 1: "1", -120: "-120",
		1000000: "1000000", 9999999: "9999999", 1e7: "1E+07", -1.5e10: "-1.5E+10",
		3.1415927: "3.141593", float64(float32(0.1)): ".1", 1.0 / 3: ".3333333", 2.0 / 3: ".6666667",
		1e-7: ".0000001", 1e-8: "1E-08", 0.0001: ".0001", 1.0 / 300: "3.333333E-03",
		99999999: "1E+08", 1234.5: "1234.5", 1.5e38: "1.5E+38",
	} {
		if got := FormatNumber7(v); got != want {
			t.Errorf("FormatNumber7(%g) = %q, want %q", v, got, want)
		}
	}
}

func TestFormatNumber16(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0", 123456789: "123456789", 0.1: ".1", 0.1 + 0.2: ".3", 1.0 / 3: ".3333333333333333",
		1e15: "1000000000000000", 1e16: "1D+16", -2.5e100: "-2.5D+100", 1e-16: ".0000000000000001",
		1e-17: "1D-17", 1.0 / 30: "3.333333333333333D-02",
	} {
		if got := FormatNumber16(v); got != want {
			t.Errorf("FormatNumber16(%g) = %q, want %q", v, got, want)
		}
	}
}

func TestNumStr(t *testing.T) {
	for _, c := range []struct {
		v    any
		want string
	}{
		{5, " 5"}, {int16(-5), "-5"}, {int32(100000), " 100000"}, {int64(0), " 0"},
		{float32(0.1), " .1"}, {float64(float32(0.1)), " .1000000014901161"}, {-1e20, "-1D+20"},
	} {
		if got := NumStr(c.v); got != c.want {
			t.Errorf("NumStr(%T %v) = %q, want %q", c.v, c.v, got, c.want)
		}
	}
}

// The text of STR$ must give the same number with VAL.
func TestValOfStr(t *testing.T) {
	for _, v := range []float64{0, -0.5, 1.5e20, 2.5e-30, 123456789} {
		if got := Val(Str(v)); got != v {
			t.Errorf("Val(%q) = %g, want %g", Str(v), got, v)
		}
	}
}

func TestPrinter(t *testing.T) {
	blanks := func(n int) string { return strings.Repeat(" ", n) }
	for _, c := range []struct {
		name  string
		print func(p *Printer)
		want  string
	}{
		{"items", func(p *Printer) { p.Item("A"); p.Item(1); p.Item(float32(-2.5)); p.Newline() }, "A 1 -2.5 |"},
		{"comma_start", func(p *Printer) { p.Comma(); p.Item("x") }, blanks(14) + "x"},
		{"comma_mid", func(p *Printer) { p.Item("hello"); p.Comma(); p.Item("x") }, "hello" + blanks(9) + "x"},
		{"comma_full_zone", func(p *Printer) { p.Item(blanks(14)); p.Comma(); p.Item("x") }, blanks(28) + "x"},
		{"tab_forward", func(p *Printer) { p.Item("A"); p.Tab(10); p.Item("B") }, "A" + blanks(8) + "B"},
		{"tab_here", func(p *Printer) { p.Item("A"); p.Tab(2); p.Item("B") }, "AB"},
		{"tab_past", func(p *Printer) { p.Item("ABC"); p.Tab(3); p.Item("D") }, "ABC|  D"},
		{"tab_low", func(p *Printer) { p.Tab(0); p.Item("A"); p.Tab(-3); p.Item("B") }, "A|B"},
		{"spc", func(p *Printer) { p.Spc(3); p.Item("A"); p.Spc(-1) }, "   A"},
		{"newline_in_text", func(p *Printer) { p.Item("abc\nd"); p.Tab(3); p.Item("e") }, "abc\nd e"},
		{"bell", func(p *Printer) { p.Item("\a"); p.Tab(3); p.Item("e") }, "\a  e"},
		{"reset", func(p *Printer) { p.Item("abc"); p.ResetColumn(0); p.Tab(3); p.Item("e") }, "abc  e"},
		{"write", func(p *Printer) { p.Write("a", 1, float32(0.5), `q"`); p.Write() }, `"a",1,.5,"q"""||`},
	} {
		var b strings.Builder
		c.print(NewPrinter(&b, "\r\n"))
		if got := strings.ReplaceAll(b.String(), "\r\n", "|"); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCP437ToUTF8(t *testing.T) {
	if len(cp437) != 128 {
		t.Fatalf("the table has %d characters, want 128", len(cp437))
	}
	for s, want := range map[string]string{
		"\xc9": "\u2554", "\xdb": "\u2588", "a\x80\xffb": "a\u00c7\u00a0b", "\xe1": "\u00df", "\xb0": "\u2591",
		"abc": "abc", "h\u00e9 \u2554": "h\u00e9 \u2554",
	} {
		got := cp437ToUTF8(s)
		if got != want || !utf8.ValidString(got) {
			t.Errorf("cp437ToUTF8(%q) = %q, want %q", s, got, want)
		}
	}
}

// Output to a pipe or a file keeps the bytes of the BASIC string.
func TestPrintToPipeIsRaw(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = w
	Out.Item("\xc9\n")
	os.Stdout = saved
	w.Close()
	buf := make([]byte, 10)
	n, _ := r.Read(buf)
	r.Close()
	if got := string(buf[:n]); got != "\xc9\n" {
		t.Errorf("got %q", got)
	}
}

func TestUsingScientificSign(t *testing.T) {
	checkUsing(t, []usingCase{
		{"##.##^^^^", 234.56, " 2.35E+02"},
		{"##.##^^^^", -234.56, "-2.35E+02"},
		{".####^^^^-", -888888, ".8889E+06-"},
		{".####^^^^-", 888888, ".8889E+06 "},
		{"+.##^^^^", 123, "+.12E+03"},
		{"+##.##^^^^", 1234, "+12.34E+02"},
		{"##.##^^^^", 0, " 0.00E+00"},
		{"###.#^^^^", 0, "  0.0E+00"},
		{"##.#^^^^", 1e100, " 1.0E+100"},
		{".##^^^^", -123, "%-.12E+03"},
	})
}

// A byte 128-255 in the format is one character.
func TestUsingRawBytes(t *testing.T) {
	if got, want := PrintUsing("\xba##\xba_\xc9", []any{5}), "\xba 5\xba\xc9"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
