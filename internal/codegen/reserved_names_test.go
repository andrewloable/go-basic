package codegen

import (
	"strings"
	"testing"
)

func TestMangleReservedNames(t *testing.T) {
	const reserved = `make len cap append copy delete close min max clear new panic recover print
		any error iota byte rune uint8 int16 int32 int64 true false nil
		rt fmt math os strconv strings
		init main basicMain rng errState fm dataPool dataIdx gosubExit
		gosub_X ret_X exit_1 end_0 step_0 sel_0 static_N line_10 label_X v_ err_`
	for _, name := range strings.Fields(reserved) {
		if got := mangleName(name); got != "b_"+name {
			t.Errorf("mangleName(%q) = %q, want %q", name, got, "b_"+name)
		}
	}
	// Only the exact spelling of the Go name is reserved.
	for name, want := range map[string]string{
		"MAKE": "MAKE", "maker": "maker", "make%": "make_pct", "fm$": "fm_str",
		"end": "end", "ENDX": "ENDX", "line": "line", "x_y": "x_y",
	} {
		if got := mangleName(name); got != want {
			t.Errorf("mangleName(%q) = %q, want %q", name, got, want)
		}
	}
}
