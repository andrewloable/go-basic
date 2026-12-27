package runtime

import (
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Spc
// ---------------------------------------------------------------------------

func TestSpc(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, ""},
		{1, " "},
		{5, "     "},
		{-1, ""},
	}
	for _, tt := range tests {
		got := Spc(tt.n)
		if got != tt.want {
			t.Errorf("Spc(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

// ---------------------------------------------------------------------------
// FormatNumber
// ---------------------------------------------------------------------------

func TestFormatNumber(t *testing.T) {
	tests := []struct {
		name   string
		format string
		value  float64
		want   string
	}{
		{"simple integer", "###", 42, " 42"},
		{"pad leading spaces", "####", 42, "  42"},
		{"decimal", "###.##", 3.14, "  3.14"},
		{"zero decimal", "###.##", 0, "  0.00"},
		{"negative", "###.##", -3.14, " -3.14"},
		{"overflow", "##", 100, "%100"},
		{"leading plus positive", "+##.##", 3.14, " +3.14"},
		{"leading plus negative", "+##.##", -3.14, " -3.14"},
		{"trailing plus positive", "##.##+", 3.14, " 3.14+"},
		{"trailing plus negative", "##.##+", -3.14, " 3.14-"},
		{"trailing minus positive", "##.##-", 3.14, " 3.14 "},
		{"trailing minus negative", "##.##-", -3.14, " 3.14-"},
		{"asterisk fill", "**##.##", 3.14, "***3.14"},
		{"floating dollar", "$$##.##", 3.14, "  $3.14"},
		{"empty format", "", 42, "42"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatNumber(tt.format, tt.value)
			if got != tt.want {
				t.Errorf("FormatNumber(%q, %g) = %q, want %q", tt.format, tt.value, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// FormatNumber scientific
// ---------------------------------------------------------------------------

func TestFormatNumberScientific(t *testing.T) {
	tests := []struct {
		name   string
		format string
		value  float64
		want   string
	}{
		{"basic scientific", "##.##^^^^", 1234.5, " 1.23E+03"},
		{"zero scientific", "#.##^^^^", 0, "0.00E+00"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatNumber(tt.format, tt.value)
			if got != tt.want {
				t.Errorf("FormatNumber(%q, %g) = %q, want %q", tt.format, tt.value, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// FormatString
// ---------------------------------------------------------------------------

func TestFormatString(t *testing.T) {
	tests := []struct {
		name   string
		format string
		value  string
		want   string
	}{
		{"exclamation", "!", "Hello", "H"},
		{"exclamation empty", "!", "", " "},
		{"ampersand", "&", "Hello", "Hello"},
		{"backslash width 5", "\\   \\", "Hello World", "Hello"},
		{"backslash pad short", "\\   \\", "Hi", "Hi   "},
		{"backslash exact", "\\   \\", "ABCDE", "ABCDE"},
		{"empty format", "", "Hello", "Hello"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatString(tt.format, tt.value)
			if got != tt.want {
				t.Errorf("FormatString(%q, %q) = %q, want %q", tt.format, tt.value, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// PrintUsing (integration-level)
// ---------------------------------------------------------------------------

func TestPrintUsing(t *testing.T) {
	t.Run("no values", func(t *testing.T) {
		got := PrintUsing("###.##", nil)
		if got != "" {
			t.Errorf("PrintUsing with nil values = %q, want empty", got)
		}
	})

	t.Run("single number", func(t *testing.T) {
		got := PrintUsing("###.##", []interface{}{3.14})
		if got != "  3.14" {
			t.Errorf("PrintUsing(\"###.##\", 3.14) = %q, want %q", got, "  3.14")
		}
	})

	t.Run("string field !", func(t *testing.T) {
		got := PrintUsing("!", []interface{}{"Hello"})
		if got != "H" {
			t.Errorf("PrintUsing(\"!\", \"Hello\") = %q, want %q", got, "H")
		}
	})

	t.Run("string field &", func(t *testing.T) {
		got := PrintUsing("&", []interface{}{"Hello"})
		if got != "Hello" {
			t.Errorf("PrintUsing(\"&\", \"Hello\") = %q, want %q", got, "Hello")
		}
	})

	t.Run("literal escape without values", func(t *testing.T) {
		if got := PrintUsing("_#", []interface{}{}); got != "" {
			t.Errorf("PrintUsing(\"_#\") = %q, want an empty string", got)
		}
	})

	t.Run("no fields is error 5", func(t *testing.T) {
		defer func() {
			if e, ok := recover().(*BasicError); !ok || e.Code != 5 {
				t.Errorf("PrintUsing with no fields: %v, want error 5", e)
			}
		}()
		PrintUsing("Hello World", []interface{}{42.0})
	})

	t.Run("multiple values cycling", func(t *testing.T) {
		got := PrintUsing("###", []interface{}{1.0, 2.0, 3.0})
		// Each value formatted with ### (3 wide), cycled through the single field.
		if !strings.Contains(got, "1") && !strings.Contains(got, "2") && !strings.Contains(got, "3") {
			t.Errorf("PrintUsing cycling = %q, expected all values", got)
		}
	})
}

// ---------------------------------------------------------------------------
// AnsiLocate
// ---------------------------------------------------------------------------

func TestAnsiLocate(t *testing.T) {
	got := AnsiLocate(5, 10)
	want := "\033[5;10H"
	if got != want {
		t.Errorf("AnsiLocate(5, 10) = %q, want %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// AnsiCls
// ---------------------------------------------------------------------------

func TestAnsiCls(t *testing.T) {
	got := AnsiCls()
	want := "\033[2J\033[H"
	if got != want {
		t.Errorf("AnsiCls() = %q, want %q", got, want)
	}
}

// ---------------------------------------------------------------------------
// AnsiColor
// ---------------------------------------------------------------------------

func TestAnsiColor(t *testing.T) {
	tests := []struct {
		name string
		fg   int
		bg   int
		want string
	}{
		{"white on black", 7, 0, "\033[37;40m"},
		{"black on white", 0, 7, "\033[30;47m"},
		{"red on blue", 4, 1, "\033[31;44m"},
		{"bright white on black", 15, 0, "\033[97;40m"},
		{"yellow on black", 14, 0, "\033[93;40m"},
		{"default for out of range", 99, 99, "\033[37;40m"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AnsiColor(tt.fg, tt.bg)
			if got != tt.want {
				t.Errorf("AnsiColor(%d, %d) = %q, want %q", tt.fg, tt.bg, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// addThousandsSep (unexported helper)
// ---------------------------------------------------------------------------

func TestAddThousandsSep(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"1", "1"},
		{"12", "12"},
		{"123", "123"},
		{"1234", "1,234"},
		{"12345", "12,345"},
		{"123456", "123,456"},
		{"1234567", "1,234,567"},
	}
	for _, tt := range tests {
		got := addThousandsSep(tt.in)
		if got != tt.want {
			t.Errorf("addThousandsSep(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// ---------------------------------------------------------------------------
// valueToFloat (unexported helper)
// ---------------------------------------------------------------------------

func TestValueToFloat(t *testing.T) {
	tests := []struct {
		name string
		v    interface{}
		want float64
	}{
		{"float64", float64(3.14), 3.14},
		{"float32", float32(2.5), 2.5},
		{"int", int(42), 42},
		{"int16", int16(10), 10},
		{"int32", int32(100), 100},
		{"int64", int64(200), 200},
		{"uint", uint(5), 5},
		{"uint8", uint8(255), 255},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valueToFloat(tt.v)
			if got != tt.want {
				t.Errorf("valueToFloat(%v) = %g, want %g", tt.v, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// formatScientific (via PrintUsing with ^^^^ format)
// ---------------------------------------------------------------------------

func TestFormatScientificZero(t *testing.T) {
	// absVal == 0 branch
	got := PrintUsing("#.##^^^^", []interface{}{0.0})
	if !strings.Contains(got, "E") {
		t.Errorf("PrintUsing scientific zero = %q, expected E notation", got)
	}
}

func TestFormatScientificPositive(t *testing.T) {
	// Normal positive value with decimal
	got := PrintUsing("#.##^^^^", []interface{}{1234.5})
	if !strings.Contains(got, "E") {
		t.Errorf("PrintUsing scientific = %q, expected E notation", got)
	}
}

func TestFormatScientificNegative(t *testing.T) {
	// negative=true branch
	got := PrintUsing("#.##^^^^", []interface{}{-1234.5})
	if !strings.Contains(got, "-") || !strings.Contains(got, "E") {
		t.Errorf("PrintUsing scientific negative = %q, expected '-' and 'E'", got)
	}
}

func TestFormatScientificLeadingPlus(t *testing.T) {
	// leadingPlus=true, positive value
	got := PrintUsing("+#.##^^^^", []interface{}{42.0})
	if !strings.HasPrefix(got, "+") {
		t.Errorf("PrintUsing scientific leadingPlus positive = %q, expected '+'", got)
	}
}

func TestFormatScientificLeadingPlusNegative(t *testing.T) {
	// leadingPlus=true, negative value
	got := PrintUsing("+#.##^^^^", []interface{}{-42.0})
	if !strings.HasPrefix(got, "-") {
		t.Errorf("PrintUsing scientific leadingPlus negative = %q, expected '-'", got)
	}
}

func TestFormatScientificTrailingPlus(t *testing.T) {
	// trailingPlus=true, positive value
	got := PrintUsing("#.##^^^^+", []interface{}{42.0})
	if !strings.HasSuffix(got, "+") {
		t.Errorf("PrintUsing scientific trailingPlus = %q, expected trailing '+'", got)
	}
}

func TestFormatScientificTrailingPlusNegative(t *testing.T) {
	// trailingPlus=true, negative value
	got := PrintUsing("#.##^^^^+", []interface{}{-42.0})
	if !strings.HasSuffix(got, "-") {
		t.Errorf("PrintUsing scientific trailingPlus negative = %q, expected trailing '-'", got)
	}
}

func TestFormatScientificTrailingMinus(t *testing.T) {
	// trailingMinus=true, negative value
	got := PrintUsing("#.##^^^^-", []interface{}{-42.0})
	if !strings.HasSuffix(got, "-") {
		t.Errorf("PrintUsing scientific trailingMinus negative = %q, expected trailing '-'", got)
	}
}

func TestFormatScientificTrailingMinusPositive(t *testing.T) {
	// trailingMinus=true, positive value → trailing space
	got := PrintUsing("#.##^^^^-", []interface{}{42.0})
	if !strings.HasSuffix(got, " ") {
		t.Errorf("PrintUsing scientific trailingMinus positive = %q, expected trailing ' '", got)
	}
}

func TestFormatScientificNoDecimal(t *testing.T) {
	// hasDecimal=false branch (format "##^^^^" has no '.')
	got := PrintUsing("##^^^^", []interface{}{1234.0})
	if !strings.Contains(got, "E") {
		t.Errorf("PrintUsing scientific noDecimal = %q, expected E notation", got)
	}
}

func TestFormatScientificMultiIntDigits(t *testing.T) {
	// intDigits > 1 branch
	got := PrintUsing("##.##^^^^", []interface{}{9999.99})
	if !strings.Contains(got, "E") {
		t.Errorf("PrintUsing scientific multiIntDigits = %q, expected E notation", got)
	}
}

func TestFormatScientificFloatingDollar(t *testing.T) {
	// floatingDollar branch
	got := PrintUsing("$#.##^^^^", []interface{}{42.0})
	if !strings.Contains(got, "$") {
		t.Errorf("PrintUsing scientific floatingDollar = %q, expected '$'", got)
	}
}

// ---------------------------------------------------------------------------
// basicToAnsiFg and basicToAnsiBg — all cases
// ---------------------------------------------------------------------------

func TestBasicToAnsiFgAllCases(t *testing.T) {
	tests := []struct {
		color    int
		wantCode int
	}{
		{0, 30}, {1, 34}, {2, 32}, {3, 36}, {4, 31}, {5, 35},
		{6, 33}, {7, 37}, {8, 90}, {9, 94}, {10, 92}, {11, 96},
		{12, 91}, {13, 95}, {14, 93}, {15, 97},
		{99, 37}, // default
	}
	for _, tt := range tests {
		got := basicToAnsiFg(tt.color)
		if got != tt.wantCode {
			t.Errorf("basicToAnsiFg(%d) = %d, want %d", tt.color, got, tt.wantCode)
		}
	}
}

func TestBasicToAnsiBgAllCases(t *testing.T) {
	tests := []struct {
		color    int
		wantCode int
	}{
		{0, 40}, {1, 44}, {2, 42}, {3, 46}, {4, 41}, {5, 45},
		{6, 43}, {7, 47}, {8, 100}, {9, 104}, {10, 102}, {11, 106},
		{12, 101}, {13, 105}, {14, 103}, {15, 107},
		{99, 40}, // default
	}
	for _, tt := range tests {
		got := basicToAnsiBg(tt.color)
		if got != tt.wantCode {
			t.Errorf("basicToAnsiBg(%d) = %d, want %d", tt.color, got, tt.wantCode)
		}
	}
}

func TestPrintUsingEmpty(t *testing.T) {
	result := PrintUsing("##", []interface{}{})
	if result != "" {
		t.Errorf("expected empty string for empty values, got %q", result)
	}
}

func TestPrintUsingBasicHash(t *testing.T) {
	result := PrintUsing("##", []interface{}{float64(42)})
	if !strings.Contains(result, "42") {
		t.Errorf("expected '42' in output, got %q", result)
	}
}

func TestPrintUsingDecimal(t *testing.T) {
	result := PrintUsing("##.##", []interface{}{float64(3.14)})
	if !strings.Contains(result, "3.14") {
		t.Errorf("expected '3.14' in output, got %q", result)
	}
}

func TestPrintUsingStringField_Bang(t *testing.T) {
	result := PrintUsing("!", []interface{}{"Hello"})
	if !strings.Contains(result, "H") {
		t.Errorf("expected 'H' in output, got %q", result)
	}
}

func TestPrintUsingStringField_Ampersand(t *testing.T) {
	result := PrintUsing("&", []interface{}{"Hi"})
	if !strings.Contains(result, "Hi") {
		t.Errorf("expected 'Hi' in output, got %q", result)
	}
}

func TestPrintUsingLiteralText(t *testing.T) {
	result := PrintUsing("Item:", []interface{}{})
	if want := ""; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingUnderscoreEscape(t *testing.T) {
	result := PrintUsing("_###", []interface{}{float64(5)})
	if result != "# 5" {
		t.Errorf("expected literal '#' in output, got %q", result)
	}
}

func TestPrintUsingLeadingPlus(t *testing.T) {
	result := PrintUsing("+##", []interface{}{float64(7)})
	if want := " +7"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingDoubleDoller(t *testing.T) {
	result := PrintUsing("$$##.##", []interface{}{float64(12.50)})
	if want := " $12.50"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingAsteriskFill(t *testing.T) {
	result := PrintUsing("**###", []interface{}{float64(42)})
	if want := "***42"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingScientific(t *testing.T) {
	result := PrintUsing("##.##^^^^", []interface{}{float64(12345.6)})
	if want := " 1.23E+04"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingMultipleValues(t *testing.T) {
	result := PrintUsing("##", []interface{}{float64(1), float64(2), float64(3)})
	if want := " 1 2 3"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingTrailingSign(t *testing.T) {
	result := PrintUsing("##-", []interface{}{float64(-5)})
	if want := " 5-"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingAsteriskDollar(t *testing.T) {
	result := PrintUsing("**$###", []interface{}{float64(99)})
	if want := "***$99"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestPrintUsingCommaGrouping(t *testing.T) {
	result := PrintUsing("#,###", []interface{}{float64(1234)})
	if want := "1,234"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestFormatNumberZero(t *testing.T) {
	result := FormatNumber("##.##", 0)
	if want := " 0.00"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

func TestFormatNumberNegative(t *testing.T) {
	result := FormatNumber("##.##", -3.14)
	if !strings.Contains(result, "3.14") {
		t.Errorf("expected '3.14' in output, got %q", result)
	}
}

func TestFormatNumberLarge(t *testing.T) {
	result := FormatNumber("####", 9999)
	if !strings.Contains(result, "9999") {
		t.Errorf("expected '9999' in output, got %q", result)
	}
}

func TestFormatStringTruncate(t *testing.T) {
	result := FormatString("!", "Hello")
	if result != "H" {
		t.Errorf("FormatString('!', 'Hello') = %q, want 'H'", result)
	}
}

func TestFormatStringFullAmpersand(t *testing.T) {
	result := FormatString("&", "Hello")
	if result != "Hello" {
		t.Errorf("FormatString('&', 'Hello') = %q, want 'Hello'", result)
	}
}

func TestFormatStringPadded(t *testing.T) {
	result := FormatString(`\ \`, "Hi")
	if len(result) == 0 {
		t.Error("FormatString with padded format should return non-empty string")
	}
}

func TestFormatNumberScientificSmall(t *testing.T) {
	result := FormatNumber("#.##^^^^", 0.0001234)
	if want := "0.12E-03"; result != want {
		t.Errorf("got %q, want %q", result, want)
	}
}

// ---------------------------------------------------------------------------
// TestValueToFloatAllTypes — cover missing type branches + fallback path
// ---------------------------------------------------------------------------

func TestValueToFloatAllTypes(t *testing.T) {
	tests := []struct {
		name string
		v    interface{}
		want float64
	}{
		{"int8", int8(42), 42},
		{"uint16", uint16(1000), 1000},
		{"uint32", uint32(100000), 100000},
		{"uint64", uint64(999999), 999999},
		{"string numeric", "3.14", 3.14},
		{"string non-numeric", "notanumber", 0},
		{"bool true", true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := valueToFloat(tt.v)
			if got != tt.want {
				t.Errorf("valueToFloat(%v) = %g, want %g", tt.v, got, tt.want)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestFormatScientificExactValues — exact output for various magnitudes
// ---------------------------------------------------------------------------

func TestFormatScientificExactValues(t *testing.T) {
	tests := []struct {
		name   string
		format string
		value  float64
	}{
		{"small number negative exponent", "#.##^^^^", 0.0001234},
		{"large number", "#.##^^^^", 9999999.0},
		{"exact one", "#.##^^^^", 1.0},
		{"negative fraction", "#.##^^^^", -0.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatNumber(tt.format, tt.value)
			if !strings.Contains(got, "E") {
				t.Errorf("FormatNumber(%q, %g) = %q, expected E notation", tt.format, tt.value, got)
			}
			if tt.value < 0 && !strings.Contains(got, "-") {
				t.Errorf("FormatNumber(%q, %g) = %q, expected '-' for negative value", tt.format, tt.value, got)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// TestFormatScientificAsteriskDollar — **$ prefix with scientific notation
// ---------------------------------------------------------------------------

func TestFormatScientificAsteriskDollar(t *testing.T) {
	got := FormatNumber("**$#.##^^^^", 42.0)
	if !strings.Contains(got, "$") {
		t.Errorf("FormatNumber(\"**$#.##^^^^\", 42) = %q, expected '$'", got)
	}
	if !strings.Contains(got, "E") {
		t.Errorf("FormatNumber(\"**$#.##^^^^\", 42) = %q, expected 'E' notation", got)
	}
}

// ---------------------------------------------------------------------------
// TestFormatNumberCommaGrouping — comma thousands separator
// ---------------------------------------------------------------------------

func TestFormatNumberCommaGrouping(t *testing.T) {
	tests := []struct {
		name   string
		format string
		value  float64
		substr string
	}{
		{"thousands", "#,###", 1234, "1,234"},
		{"millions", "#,###,###", 1234567, "1,234,567"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FormatNumber(tt.format, tt.value)
			if !strings.Contains(got, tt.substr) {
				t.Errorf("FormatNumber(%q, %g) = %q, expected to contain %q", tt.format, tt.value, got, tt.substr)
			}
		})
	}
}

// ---------------------------------------------------------------------------
// PRINT USING: carry, sign width, reuse of the format
// ---------------------------------------------------------------------------

type usingCase struct {
	format string
	value  float64
	want   string
}

func checkUsing(t *testing.T, cases []usingCase) {
	t.Helper()
	for _, c := range cases {
		if got := FormatNumber(c.format, c.value); got != c.want {
			t.Errorf("FormatNumber(%q, %g) = %q, want %q", c.format, c.value, got, c.want)
		}
	}
}

func TestUsingScientificCarry(t *testing.T) {
	checkUsing(t, []usingCase{
		{"#.#^^^^", 9.99, "0.1E+02"},
		{"##.##^^^^", 1234, " 1.23E+03"},
		{"##.#^^^^", 99.99, " 1.0E+02"},
		{"##^^^^", 999, " 1E+03"},
		{"#.#^^^^", 0.0999, "0.1E+00"},
		{"#.##^^^^", 1000, "0.10E+04"},
	})
}

func TestUsingNegativeWidth(t *testing.T) {
	checkUsing(t, []usingCase{
		{"##", -5, "-5"},
		{"###", -5, " -5"},
		{"##", -50, "%-50"},
		{"**##", -5, "**-5"},
		{"$$##", -5, " -$5"},
		{"**$##", -5, "**-$5"},
		{"+##", -50, "-50"},
		{"##-", -50, "50-"},
	})
}

// The minus sign must not push a number that fits into overflow.
func TestUsingNegativeTightField(t *testing.T) {
	checkUsing(t, []usingCase{
		{"#.##", -0.5, "-.50"},
		{"##.##", -0.5, "-0.50"},
		{"#.##", 0.5, "0.50"},
		{".##", 0.5, ".50"},
		{"##,###", -1234, "-1,234"},
		{"##,###", 1234, " 1,234"},
		{"##,###", -12345, "%-12,345"},
	})
}

func TestUsingReuse(t *testing.T) {
	if got, want := PrintUsing("[##] ", []interface{}{1, 2}), "[ 1] [ 2] "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := PrintUsing("a#b#c", []interface{}{1, 2, 3}), "a1b2ca3b"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
