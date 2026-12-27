package codegen

import (
	"strings"
	"testing"

	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
	"github.com/andrewloable/go-basic/internal/semantic"
)

// deviceImports returns which of the packages window and sound the generated
// code of src imports.
func deviceImports(t *testing.T, src string) (window, sound bool) {
	t.Helper()
	p := parser.New(lexer.New(src))
	program := p.ParseProgram()
	table, semErrs := semantic.NewResolver(program).Resolve()
	if errs := append(p.Errors(), semErrs...); len(errs) > 0 {
		t.Fatalf("%q: %v", src, errs)
	}
	out, err := New().Generate(program, table)
	if err != nil {
		t.Fatalf("%q: %v", src, err)
	}
	return strings.Contains(out, "\t_ \"github.com/andrewloable/go-basic/runtime/window\"\n"),
		strings.Contains(out, "\t_ \"github.com/andrewloable/go-basic/runtime/sound\"\n")
}

func TestTextProgramHasNoWindow(t *testing.T) {
	for _, src := range []string{
		"PRINT \"SCREEN 9: BEEP rt.Pset(1)\"",
		"INPUT A$\nLINE INPUT B$\nK$ = INKEY$",
		"OPEN \"x\" FOR OUTPUT AS #1\nPRINT #1, 1\nCLOSE #1",
		"OPEN \"x\" FOR BINARY AS #1\nGET #1, 1, A%\nPUT #1, 1, A%\nCLOSE #1",
		"CLS\nLOCATE 2, 3\nCOLOR 7, 1\nVIEW PRINT 2 TO 10\nWIDTH 80",
		"SCREEN 0\nCLS",
		"ON ERROR GOTO H\nERROR 5\nEND\nH: RESUME NEXT",
	} {
		if window, sound := deviceImports(t, src); window || sound {
			t.Errorf("%q: window %t, sound %t, want neither", src, window, sound)
		}
	}
}

func TestGraphicsAndSoundImports(t *testing.T) {
	const none, window, sound = 0, 1, 2
	for src, want := range map[string]int{
		"SCREEN 9":                           window,
		"M = 0\nSCREEN M":                    window,
		"SCREEN 0\nSCREEN 13":                window,
		"PSET (1,1)":                         window,
		"PRESET (1,1)":                       window,
		"LINE (1,1)-(2,2)":                   window,
		"LINE -(2,2), 3, BF":                 window,
		"CIRCLE (9,9), 5":                    window,
		"PAINT (1,1)":                        window,
		"DRAW \"U5\"":                        window,
		"PALETTE":                            window,
		"PALETTE 1, 2":                       window,
		"DIM A%(15)\nPALETTE USING A%(0)":    window,
		"VIEW":                               window,
		"VIEW (1,1)-(9,9)":                   window,
		"WINDOW":                             window,
		"WINDOW (0,0)-(1,1)":                 window,
		"DIM A%(99)\nGET (0,0)-(3,3), A%":    window,
		"DIM A%(99)\nPUT (0,0), A%":          window,
		"X = POINT(1, 1)":                    window,
		"X = point(0)":                       window,
		"PRINT 1 + PMAP(1, 0)":               window,
		"SOUND 440, 1":                       sound,
		"PLAY \"A\"":                         sound,
		"BEEP":                               0,
		"SCREEN 9\nBEEP":                     window | sound,
		"SUB S\nPSET (1,1)\nEND SUB\nCALL S": window,
		"SUB S\nBEEP\nEND SUB\nCALL S":       0,
		"IF A = 1 THEN BEEP ELSE SCREEN 9":   window | sound,
		"IF A = 1 THEN\nELSEIF A = 2 THEN\nBEEP\nEND IF":               0,
		"SELECT CASE A\nCASE 1\nSCREEN 7\nCASE ELSE\nBEEP\nEND SELECT": window | sound,
		"FOR I = 1 TO 2: WHILE A: DO: SOUND 99, 1: LOOP: WEND: NEXT":   sound,
		"DEF FNA(X) = POINT(X, 1)\nPRINT FNA(1)":                       window,
		"DEF FNA(X)\nBEEP\nFNA = X\nEND DEF\nPRINT FNA(1)":             0,
		"FUNCTION F(X)\nSCREEN 1\nF = 1\nEND FUNCTION\nPRINT F(1)":     window,
		"GOSUB 10\nEND\n10 PLAY \"C\"\nRETURN":                         sound,
	} {
		got := none
		w, s := deviceImports(t, src)
		if w {
			got |= window
		}
		if s {
			got |= sound
		}
		if got != want {
			t.Errorf("%q: imports %d, want %d (1 = window, 2 = sound)", src, got, want)
		}
	}
}
