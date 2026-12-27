package runtime

import (
	"math"
	"testing"
)

// The conversions that Go inlines keep the rounding and the limits of BASIC.
func TestInlinedConversions(t *testing.T) {
	nan, inf := math.NaN(), math.Inf(1)
	for _, tc := range []struct {
		x      float64
		want16 int16
		err16  int
		want32 int32
		err32  int
	}{
		{x: 2.5, want16: 2, want32: 2},
		{x: 3.5, want16: 4, want32: 4},
		{x: -2.5, want16: -2, want32: -2},
		{x: math.Copysign(0, -1)},
		{x: -.5},
		{x: 32767.49, want16: 32767, want32: 32767},
		{x: 32767.5, err16: 6, want32: 32768},
		{x: -32768.5, want16: -32768, want32: -32768},
		{x: -32768.51, err16: 6, want32: -32769},
		{x: 2147483647, err16: 6, want32: 2147483647},
		{x: 2147483647.49, err16: 6, want32: 2147483647},
		{x: 2147483647.5, err16: 6, err32: 6},
		{x: 2147483648, err16: 6, err32: 6},
		{x: -2147483648.5, err16: 6, want32: -2147483648},
		{x: -2147483649, err16: 6, err32: 6},
		{x: 4294967296, err16: 6, err32: 6},
		{x: nan, err16: 6, err32: 6},
		{x: inf, err16: 6, err32: 6},
		{x: -inf, err16: 6, err32: 6},
	} {
		var got16 int16
		var got32 int32
		if code := panicCode(func() { got16 = ToInt16(tc.x) }); code != tc.err16 || got16 != tc.want16 {
			t.Errorf("ToInt16(%v) = %d, error %d, want %d, error %d", tc.x, got16, code, tc.want16, tc.err16)
		}
		if code := panicCode(func() { got32 = ToInt32(tc.x) }); code != tc.err32 || got32 != tc.want32 {
			t.Errorf("ToInt32(%v) = %d, error %d, want %d, error %d", tc.x, got32, code, tc.want32, tc.err32)
		}
		if tc.x != math.Trunc(tc.x) || math.Abs(tc.x) > 1<<40 || tc.x != tc.x {
			continue
		}
		n := int(tc.x)
		got16, got32 = 0, 0
		if code := panicCode(func() { got16 = IntToInt16(n) }); code != tc.err16 || got16 != tc.want16 {
			t.Errorf("IntToInt16(%d) = %d, error %d, want %d, error %d", n, got16, code, tc.want16, tc.err16)
		}
		if code := panicCode(func() { got32 = IntToInt32(n) }); code != tc.err32 || got32 != tc.want32 {
			t.Errorf("IntToInt32(%d) = %d, error %d, want %d, error %d", n, got32, code, tc.want32, tc.err32)
		}
	}
	for _, n := range []int{32767, -32768} {
		if got := IntToInt16(n); int(got) != n {
			t.Errorf("IntToInt16(%d) = %d", n, got)
		}
	}
	for _, n := range []int{32768, -32769, 65536} {
		if code := panicCode(func() { IntToInt16(n) }); code != 6 {
			t.Errorf("IntToInt16(%d): error %d, want 6", n, code)
		}
	}
}

func TestIntDivMod(t *testing.T) {
	for _, tc := range []struct{ a, b, div, mod int }{
		{7, 2, 3, 1}, {-7, 2, -3, -1}, {7, -2, -3, 1}, {-7, -2, 3, -1},
		{-2147483648, -1, 2147483648, 0},
	} {
		if div, mod := IntDiv(tc.a, tc.b), IntMod(tc.a, tc.b); div != tc.div || mod != tc.mod {
			t.Errorf("%d, %d: IntDiv = %d, IntMod = %d, want %d, %d", tc.a, tc.b, div, mod, tc.div, tc.mod)
		}
	}
	for name, f := range map[string]func(){"IntDiv": func() { IntDiv(1, 0) }, "IntMod": func() { IntMod(1, 0) }} {
		if code := panicCode(f); code != 11 {
			t.Errorf("%s by 0: error %d, want 11", name, code)
		}
	}
}

// writeLog keeps the text of each write.
type writeLog []string

func (w *writeLog) Write(p []byte) (int, error) {
	*w = append(*w, string(p))
	return len(p), nil
}

func (w *writeLog) expect(t *testing.T, name string, want ...string) {
	t.Helper()
	if len(*w) != len(want) {
		t.Errorf("%s: %d writes %q, want %q", name, len(*w), *w, want)
		return
	}
	for i := range want {
		if (*w)[i] != want[i] {
			t.Errorf("%s: write %d = %q, want %q", name, i+1, (*w)[i], want[i])
		}
	}
}

func TestPrintWritesOnce(t *testing.T) {
	var log writeLog
	p := NewScreenPrinter(&log)
	p.Hold()
	p.Item(1)
	p.Item("b")
	p.Comma()
	if p.Pos() != 15 {
		t.Errorf("Pos = %d while the text is held, want 15", p.Pos())
	}
	p.Item(int16(3))
	p.Tab(5) // on the next line
	p.Item("d")
	p.Item(float32(.5))
	p.Newline()
	log.expect(t, "five items", " 1 b           3 \n    d .5 \n")

	log = nil
	p.HoldItem("a")
	p.Comma()
	p.Show()
	p.Item("b")
	log.expect(t, "Show", "a             ", "b")

	log = nil
	p.Write(1, "x", 2.5)
	log.expect(t, "WRITE", "1,\"x\",2.5\n")
}

// An error shows the text of the interrupted PRINT before the handler runs.
func TestErrorShowsHeldText(t *testing.T) {
	var log writeLog
	defer func(old *Printer) { Out = old }(Out)
	Out = NewScreenPrinter(&log)
	es := NewErrorState()
	es.SetHandler("H", func() int {
		log.expect(t, "in the handler", "before")
		es.ClearError()
		return ResumeNext
	})
	es.Trap(func() {
		Out.Hold()
		Out.Item("before")
		Out.Item(IntMod(1, 0))
		Out.Newline()
	})
	Out.Item("after")
	log.expect(t, "at the end", "before", "after")
}
