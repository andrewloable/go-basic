package parser

import (
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

func TestNamesKeepFirstSpelling(t *testing.T) {
	prog, errs := parse("Foo = 1\nFOO = 2\n")
	expectNoErrors(t, errs)
	for i := 0; i < 2; i++ {
		id := getStmt[*ast.LetStatement](t, prog, i).Name
		if id.Name != "Foo" {
			t.Errorf("statement %d: got name %+v, want Foo", i, id)
		}
	}
}

func TestDataWordsKeepOwnSpelling(t *testing.T) {
	prog, errs := parse("Foo = 1\nDATA foo, FOO Bar\n")
	expectNoErrors(t, errs)
	data := getStmt[*ast.DataStatement](t, prog, 1)
	want := []string{"foo", "FOO Bar"}
	if len(data.Values) != len(want) {
		t.Fatalf("got %d values, want %d", len(data.Values), len(want))
	}
	for i, w := range want {
		if s, ok := data.Values[i].(*ast.StringLiteral); !ok || s.Value != w {
			t.Errorf("value %d: got %+v, want %q", i, data.Values[i], w)
		}
	}
}
