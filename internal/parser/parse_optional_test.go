package parser

import (
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

func TestParseOptionalArgs(t *testing.T) {
	locate := []struct {
		src      string
		row, col bool
	}{
		{"LOCATE", false, false},
		{"LOCATE 5", true, false},
		{"LOCATE , 5", false, true},
		{"LOCATE , , 0", false, false},
		{"LOCATE 1, 2, 0, 6, 7: PRINT", true, true},
	}
	for _, tt := range locate {
		prog, errs := parse(tt.src)
		expectNoErrors(t, errs)
		s := getStmt[*ast.LocateStatement](t, prog, 0)
		if (s.Row != nil) != tt.row || (s.Col != nil) != tt.col {
			t.Errorf("%s: row %v, col %v", tt.src, s.Row, s.Col)
		}
	}
	color := []struct {
		src            string
		fg, bg, border bool
	}{
		{"COLOR 4", true, false, false},
		{"COLOR , 1", false, true, false},
		{"COLOR , , 2", false, false, true},
		{"COLOR 1, , 2", true, false, true},
	}
	for _, tt := range color {
		prog, errs := parse(tt.src)
		expectNoErrors(t, errs)
		s := getStmt[*ast.ColorStatement](t, prog, 0)
		if (s.Foreground != nil) != tt.fg || (s.Background != nil) != tt.bg || (s.Border != nil) != tt.border {
			t.Errorf("%s: fg %v, bg %v, border %v", tt.src, s.Foreground, s.Background, s.Border)
		}
	}
	if _, errs := parse("LOCATE 1, 2, 3, 4, 5, 6"); len(errs) == 0 {
		t.Error("no error for six LOCATE arguments")
	}
}

func TestParseSleep(t *testing.T) {
	for src, hasArg := range map[string]bool{"SLEEP": false, "SLEEP 1": true, "SLEEP: CLS": false, "IF A THEN SLEEP ELSE CLS": false} {
		prog, errs := parse(src)
		expectNoErrors(t, errs)
		stmt := prog.Statements[0]
		if i, ok := stmt.(*ast.IfStatement); ok {
			stmt = i.ThenBlock[0]
		}
		s, ok := stmt.(*ast.DelayStatement)
		if !ok || !s.IsSleep || (s.Seconds != nil) != hasArg {
			t.Errorf("%s: got %#v", src, stmt)
		}
	}
}

func TestParseMidAssignBadTarget(t *testing.T) {
	for _, src := range []string{`MID$("abc", 1) = "x"`, `MID$(A$) = "x"`, `MID$(LEFT$(A$, 2), 1) = "x"`} {
		if _, errs := parse(src); len(errs) == 0 {
			t.Errorf("%s: no error", src)
		}
	}
}
