package runtime

import (
	"math"
	"testing"
)

// raised returns the code of the BASIC error that f raises, or 0.
func raised(t *testing.T, f func()) (code int) {
	t.Helper()
	defer func() {
		switch r := recover().(type) {
		case nil:
		case *BasicError:
			code = r.Code
		default:
			t.Errorf("panic %v is not a BASIC error", r)
		}
	}()
	f()
	return 0
}

func TestErrorChecks(t *testing.T) {
	defer ScreenMode(0)
	ScreenMode(0)
	for _, tc := range []struct {
		name string
		f    func()
		want int
	}{
		{"Left", func() { Left("HELLO", -1) }, 5},
		{"Right", func() { Right("HELLO", -1) }, 5},
		{"Mid start 0", func() { Mid("HELLO", 0, 3) }, 5},
		{"Mid start -5", func() { Mid("HELLO", -5, 3) }, 5},
		{"Mid length", func() { Mid("HELLO", 1, -1) }, 5},
		{"Mid length past end", func() { Mid("HELLO", 9, -1) }, 5},
		{"Instr 0", func() { Instr(0, "HELLO", "HE") }, 5},
		{"Instr -1", func() { Instr(-1, "HELLO", "HE") }, 5},
		{"Space", func() { Space(-1) }, 5},
		{"StringRepeat", func() { StringRepeat(-1, 'A') }, 5},
		{"Pow zero", func() { Pow(0, -1) }, 11},
		{"Pow overflow", func() { Pow(10, 400) }, 6},
		{"Pow negative base", func() { Pow(-8, 0.5) }, 5},
		{"Pow negative base valid", func() { Pow(-8, 3) }, 0},
		{"Pow underflow", func() { Pow(10, -400) }, 0},
		{"Exp overflow", func() { Exp(1000) }, 6},
		{"Exp2 overflow", func() { Exp2(math.MaxInt16) }, 6},
		{"Exp10 overflow", func() { Exp10(400) }, 6},
		{"Raise 0", func() { Raise(0) }, 5},
		{"Raise 255", func() { Raise(255) }, 255},
		{"TriggerError 300", func() { NewErrorState().TriggerError(300, 0) }, 5},
		{"OnIndex -1", func() { OnIndex(-1) }, 5},
		{"OnIndex 255", func() { OnIndex(255) }, 0},
		{"OnIndex 256", func() { OnIndex(256) }, 5},
		{"DataNumber", func() { DataNumber("abc") }, 2},
		{"DataNumber valid", func() { DataNumber(" -1.5D3 ") }, 0},
		{"DataNumber empty", func() { DataNumber("") }, 0},
		{"Screen 77", func() { ScreenMode(77) }, 5},
		{"Screen 3 (not available here)", func() { ScreenMode(3) }, 0},
		{"Locate row", func() { Locate(99, 1) }, 5},
		{"Locate row 0", func() { Locate(0, 1) }, 5},
		{"Locate column", func() { Locate(1, 81) }, 5},
		{"Locate left out", func() { Locate(-1, -1) }, 0},
		{"ViewPrint", func() { ViewPrint(1, 99) }, 5},
		{"ViewPrint order", func() { ViewPrint(9, 8) }, 5},
		{"ViewPrint full", func() { ViewPrint(1, 25) }, 0},
		{"PrintUsing", func() { PrintUsing("", []any{1}) }, 5},
	} {
		if got := raised(t, tc.f); got != tc.want {
			t.Errorf("%s: error %d, want %d", tc.name, got, tc.want)
		}
	}
}
