package runtime

import (
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

func withInput(t *testing.T, text string) {
	t.Helper()
	setStdin(strings.NewReader(text))
	t.Cleanup(func() { setStdin(os.Stdin) })
}

func TestReadLine(t *testing.T) {
	withInput(t, "one\r\n\nlast")
	for _, want := range []string{"one", "", "last"} {
		if got, err := readLine(false); err != nil || got != want {
			t.Errorf("readLine(false) = %q, %v; want %q", got, err, want)
		}
	}
	_, err := readLine(false)
	if !errors.Is(err, io.EOF) || ErrorCode(err) != 62 {
		t.Errorf("at the end: error %v, want io.EOF (BASIC error 62)", err)
	}
}

func TestInputPrompt(t *testing.T) {
	withInput(t, "a, \"b\"\npartial")
	for _, want := range []string{`a, "b"`, "partial"} {
		if got, err := InputPrompt(""); err != nil || got != want {
			t.Errorf("InputPrompt() = %q, %v; want %q", got, err, want)
		}
	}
}

func TestInputSplitLine(t *testing.T) {
	// The first two lines do not fit: number of values, not a number.
	withInput(t, "1\ny,x,3\n  1, \"a,b\" , 3\n")
	var n int16
	var f [][]float32
	got, err := InputSplitLine("", n, "", f)
	if want := []string{"1", "a,b", "3"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("InputSplitLine() = %q, %v; want %q", got, err, want)
	}
	if _, err := InputSplitLine("", n); !errors.Is(err, io.EOF) {
		t.Errorf("at the end: error %v, want io.EOF", err)
	}
}

func TestSplitInput(t *testing.T) {
	tests := []struct {
		line, types string
		want        []string // nil: does not fit
	}{
		{"1, 2 , 3", "###", []string{"1", "2", "3"}},
		{`"a,b",c`, "$$", []string{"a,b", "c"}},
		{"", "#", []string{""}},
		{"", "$", []string{""}},
		{"-1.5e3", "#", []string{"-1.5E3"}},
		{"1d3", "#", []string{"1E3"}},
		{"1,2", "#", nil},
		{"1", "##", nil},
		{"12abc", "#", nil},
		{"1 2", "#", nil},
		{`"5"`, "#", nil},
	}
	for _, tt := range tests {
		got, ok := SplitInput(tt.line, tt.types)
		if ok != (tt.want != nil) || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("SplitInput(%q, %q) = %q, %v; want %q", tt.line, tt.types, got, ok, tt.want)
		}
	}
}

func TestStoreInput(t *testing.T) {
	var s string
	var i int16
	var l int32
	var f float32
	var d float64
	for _, err := range []error{StoreInput(&s, "x"), StoreInput(&i, "2.6"), StoreInput(&l, "70000"), StoreInput(&f, "1.5"), StoreInput(&d, "")} {
		if err != nil {
			t.Error(err)
		}
	}
	if s != "x" || i != 3 || l != 70000 || f != 1.5 || d != 0 {
		t.Errorf("got %q %d %d %g %g", s, i, l, f, d)
	}
	if err := StoreInput(&i, "40000"); err == nil || ErrorCode(err) != 6 {
		t.Errorf("40000 in an integer: error %v, want Overflow", err)
	}
}
