package parser

import (
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

func TestParseViewArgs(t *testing.T) {
	prog, errs := parse("VIEW (1,2)-(3,4)")
	expectNoErrors(t, errs)
	s := getStmt[*ast.ViewStatement](t, prog, 0)
	if s.X1 == nil || s.Y1 == nil || s.X2 == nil || s.Y2 == nil {
		t.Fatalf("missing coordinates: %+v", s)
	}
	if s.FillColor != nil || s.BorderColor != nil || s.IsScreen {
		t.Errorf("unexpected fill, border or SCREEN: %+v", s)
	}
}

func TestParseViewForms(t *testing.T) {
	for _, tc := range []struct {
		src                          string
		coords, screen, fill, border bool
	}{
		{"VIEW", false, false, false, false},
		{"VIEW SCREEN (1,2)-(3,4)", true, true, false, false},
		{"VIEW (1,2)-(3,4), 1", true, false, true, false},
		{"VIEW (1,2)-(3,4), , 7", true, false, false, true},
		{"VIEW (1,2)-(3,4), 1, 7", true, false, true, true},
		{"VIEW (1,2)-(3,4) ' note", true, false, false, false},
	} {
		// The statement must end at a colon and at ELSE.
		for _, src := range []string{tc.src, tc.src + ": BEEP", "IF A THEN " + tc.src + " ELSE BEEP"} {
			if tc.src[len(tc.src)-1] == 'e' && src != tc.src {
				continue // text after a comment belongs to it
			}
			prog, errs := parse(src)
			expectNoErrors(t, errs)
			stmt := prog.Statements[0]
			if ifStmt, ok := stmt.(*ast.IfStatement); ok {
				if len(ifStmt.ThenBlock) != 1 || len(ifStmt.ElseBlock) != 1 {
					t.Fatalf("%s: wrong branches: %+v", src, ifStmt)
				}
				stmt = ifStmt.ThenBlock[0]
			}
			s, ok := stmt.(*ast.ViewStatement)
			if !ok {
				t.Fatalf("%s: got %T", src, stmt)
			}
			if (s.X1 != nil) != tc.coords || s.IsScreen != tc.screen ||
				(s.FillColor != nil) != tc.fill || (s.BorderColor != nil) != tc.border {
				t.Errorf("%s: got %+v", src, s)
			}
		}
	}
}

func TestParseWindowForms(t *testing.T) {
	for _, tc := range []struct {
		src            string
		coords, screen bool
	}{
		{"WINDOW", false, false},
		{"WINDOW: BEEP", false, false},
		{"WINDOW (-1,1)-(1,-1)", true, false},
		{"WINDOW SCREEN (0,0)-(1,1): BEEP", true, true},
	} {
		prog, errs := parse(tc.src)
		expectNoErrors(t, errs)
		s := getStmt[*ast.WindowStatement](t, prog, 0)
		if (s.X1 != nil && s.Y1 != nil && s.X2 != nil && s.Y2 != nil) != tc.coords || s.IsScreen != tc.screen {
			t.Errorf("%s: got %+v", tc.src, s)
		}
	}
}

func TestParseViewWindowErrors(t *testing.T) {
	for _, src := range []string{"VIEW 5", "VIEW (1,2)", "WINDOW (1,2)-3", "WINDOW SCREEN"} {
		if _, errs := parse(src); len(errs) == 0 {
			t.Errorf("%s: expected a parse error", src)
		}
	}
}

func TestParseGraphicsStep(t *testing.T) {
	prog, errs := parse("CIRCLE STEP (3,3), 4\nPAINT STEP (1,1), 2\n" +
		"LINE STEP(1,1)-STEP(4,4), 3, BF\nLINE -(6,6)\nLINE -STEP(6,6)\n")
	expectNoErrors(t, errs)
	if s := getStmt[*ast.CircleStmt](t, prog, 0); !s.IsStep || s.Radius == nil {
		t.Errorf("CIRCLE STEP: %+v", s)
	}
	if s := getStmt[*ast.PaintStmt](t, prog, 1); !s.IsStep || s.FillColor == nil {
		t.Errorf("PAINT STEP: %+v", s)
	}
	if s := getStmt[*ast.LineStmt](t, prog, 2); !s.IsStep || !s.IsStep2 || s.BoxMode != "BF" {
		t.Errorf("LINE STEP-STEP: %+v", s)
	}
	if s := getStmt[*ast.LineStmt](t, prog, 3); s.X1 != nil || s.IsStep || s.IsStep2 {
		t.Errorf("LINE -(x,y): %+v", s)
	}
	if s := getStmt[*ast.LineStmt](t, prog, 4); s.X1 != nil || s.IsStep || !s.IsStep2 {
		t.Errorf("LINE -STEP(x,y): %+v", s)
	}
}
