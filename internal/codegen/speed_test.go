package codegen

import (
	"strings"
	"testing"
)

// The generated code uses the helpers that Go can inline, and checks only what
// can fail.
func TestIntegerHelpers(t *testing.T) {
	const dims = "DIM A AS INTEGER, B AS INTEGER, L AS LONG, X AS SINGLE\nDIM V(10)\n"
	for _, tc := range []struct{ src, want string }{
		{"A = A + 1", "A = rt.IntToInt16((int(A) + 1))"},
		{"L = A * B", "L = int32((int(A) * int(B)))"},
		{"L = L + 1", "L = rt.IntToInt32((int(L) + 1))"},
		{"A = X", "A = rt.ToInt16(float64(X))"},
		{"A = 40000", "A = rt.ToInt16(float64(40000))"},
		{"A = L MOD 7", "A = int16((int(L) % 7))"},
		{"A = L mod 7", "A = int16((int(L) % 7))"},
		{"A = L MOD 40000", "A = rt.IntToInt16((int(L) % 40000))"},
		{"A = L \\ 7", "A = rt.IntToInt16((int(L) / 7))"},
		{"A = A \\ 7", "A = int16((int(A) / 7))"},
		{"A = A \\ -1", "A = rt.IntToInt16((int(A) / int((-1))))"},
		{"L = A MOD B", "rt.IntMod(int(A), int(B))"},
		{"L = A \\ 0", "rt.IntDiv(int(A), 0)"},
		{"L = (L + 1) \\ B", "rt.IntDiv(int(rt.IntToInt32(((int(L) + 1)))), int(B))"},
		{"L = A MOD 3000000000", "int(rt.IntToInt32(3000000000))"},
		{"L = X MOD B", "rt.Mod(float64(X), float64(B))"},
		{"X = V(X)", "V[int(rt.ToInt32(float64(X)))]"},
	} {
		if out := generateFromSource(t, dims+tc.src+"\n"); !strings.Contains(out, tc.want) {
			t.Errorf("%s: no %q in\n%s", tc.src, tc.want, out)
		}
	}
}

// printCalls returns the methods of rt.Out that the program calls, in order.
func printCalls(src string) string {
	var calls []string
	for _, line := range strings.Split(src, "\n") {
		if call, ok := strings.CutPrefix(strings.TrimSpace(line), "rt.Out."); ok {
			calls = append(calls, call[:strings.Index(call, "(")])
		}
	}
	return strings.Join(calls, " ")
}

func TestPrintHoldsText(t *testing.T) {
	const fn = "\nEND\nFUNCTION F (N)\nPRINT\nF = N\nEND FUNCTION\n"
	for _, tc := range []struct{ src, want string }{
		{`PRINT "a"; 1; X; X + 1; LEFT$("b", 1)`, "Hold Item Item Item Item Item Newline"},
		{`PRINT "a"`, "Hold Item Newline"},
		{`PRINT "a";`, "Item"},
		{`PRINT "a", TAB(20);`, "Hold Item Comma Tab Show"},
		{`PRINT USING "##"; X`, "HoldUsing Newline"},
		{`PRINT USING "##"; X;`, "Using"},
		{`PRINT "a"; INKEY$; "b"`, "Item HoldItem Item Newline"},
		{`PRINT "a"; "b"; F(1)` + fn, "Hold Item Item Show HoldItem Newline Newline"},
		{`PRINT "a"; "b"; TAB(F(1)); "c"` + fn, "Hold Item Item Show Tab Hold Item Newline Newline"},
	} {
		if got := printCalls(generateFromSource(t, tc.src+"\n")); got != tc.want {
			t.Errorf("%.40s: %s, want %s", tc.src, got, tc.want)
		}
	}
}
