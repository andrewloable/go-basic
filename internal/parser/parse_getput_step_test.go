package parser

import (
	"testing"

	"github.com/andrewloable/go-basic/internal/ast"
)

func TestParseGetPutStep(t *testing.T) {
	for _, tc := range []struct {
		src         string
		step, step2 bool
	}{
		{"GET (1,2)-(3,4), A", false, false},
		{"GET STEP (1,2)-(3,4), A", true, false},
		{"GET (1,2)-STEP(3,4), A", false, true},
		{"GET STEP (1,2)-STEP(3,4), A", true, true},
	} {
		prog, errs := parse(tc.src)
		expectNoErrors(t, errs)
		s := getStmt[*ast.GraphicsGetStatement](t, prog, 0)
		if s.IsStep != tc.step || s.IsStep2 != tc.step2 || s.X2 == nil || s.Y2 == nil || s.ArrayVar == nil {
			t.Errorf("%s: got %+v", tc.src, s)
		}
	}
	for _, step := range []bool{false, true} {
		src := "PUT (1,2), A, PSET"
		if step {
			src = "PUT STEP (1,2), A, PSET"
		}
		prog, errs := parse(src)
		expectNoErrors(t, errs)
		s := getStmt[*ast.GraphicsPutStatement](t, prog, 0)
		if s.IsStep != step || s.ArrayVar == nil || s.Action != "PSET" {
			t.Errorf("%s: got %+v", src, s)
		}
	}
	for _, src := range []string{"GET STEP 1, 2", "PUT STEP 1, 2"} {
		if _, errs := parse(src); len(errs) == 0 {
			t.Errorf("%s: expected a parse error", src)
		}
	}
}
