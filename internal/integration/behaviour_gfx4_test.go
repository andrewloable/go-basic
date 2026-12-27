package integration

import (
	"strings"
	"testing"
)

func TestBehaviourGfx4(t *testing.T) {
	// In SCREEN 9 a sprite of 4 x 4 points has 20 bytes: 10 integers.
	const start = "ON ERROR GOTO H\nSCREEN 9\nPSET (1,1), 3\n"
	const handler = "END\nH: PRINT \"E\"; ERR;: RESUME NEXT\n"
	runBehaviour(t, skipVM(vmNoGraphics, []behaviourCase{
		// The callers give the number of dimensions of the parameter.
		{name: "gfx4_get_param", want: "3",
			src: "SCREEN 9\nPSET (1,1), 3\nDIM A%(3,50)\nCALL S(A%())\nPUT (20,20),A%,PSET\nPRINT POINT(21,21)\n" +
				"SUB S(P%())\nGET (0,0)-(3,3),P%\nEND SUB\n"},
		{name: "gfx4_put_param_nested", want: "3 3",
			src: "SCREEN 9\nPSET (1,1), 3\nDIM A(1 TO 3,50) AS INTEGER, B(20) AS INTEGER\nGET (0,0)-(3,3),A\nGET (0,0)-(3,3),B\n" +
				"CALL S(A())\nCALL U(B())\nPRINT POINT(21,21); POINT(31,31)\n" +
				"SUB S(P() AS INTEGER)\nCALL T(P())\nEND SUB\nSUB T(Q() AS INTEGER)\nPUT (20,20),Q,PSET\nEND SUB\n" +
				"SUB U(P() AS INTEGER)\nPUT (30,30),P(),PSET\nEND SUB\n"},
		{name: "gfx4_base1", want: "4 4 3 E 5 3",
			src: "OPTION BASE 1\n" + start + "DIM A%(10), C%(9)\nGET (0,0)-(3,3),A%\nPRINT A%(1); A%(2);\n" +
				"PUT (20,20),A%,PSET\nPRINT POINT(21,21);\nGET (0,0)-(3,3),C%\nPUT (30,30),A%(1),PSET\nPRINT POINT(31,31)\n" + handler},
		{name: "gfx4_base1_2d", want: "4 4 3 E 5 E 9 3",
			src: "OPTION BASE 1\n" + start + "DIM A%(2,5), C%(3,3)\nGET (0,0)-(3,3),A%\nPRINT A%(1,1); A%(2,1);\n" +
				"PUT (20,20),A%(1,1),PSET\nPRINT POINT(21,21);\nGET (0,0)-(3,3),C%\nPUT (0,0),A%(3,1)\nS A%()\nPRINT POINT(41,41)\n" +
				handler + "SUB S(P%())\nPUT (40,40),P%,PSET\nEND SUB\n"},
		// A lower bound 0 is used, also in the SUB.
		{name: "gfx4_base1_explicit", want: "0 4 1 4 0 E 5",
			src: "OPTION BASE 1\n" + start + "DIM A%(0 TO 9), C%(10), D%(0 TO 8)\nS A%()\nPRINT A%(0);\nS C%()\nPRINT C%(1);\nS D%()\n" +
				handler + "SUB S(P%())\nPRINT LBOUND(P%);\nGET (0,0)-(3,3),P%\nEND SUB\n"},
		{name: "gfx4_palette_using", want: "a b E 5 c E 5 ok",
			src: "ON ERROR GOTO H\nDIM P(15) AS INTEGER, L&(1,255), S%(14)\nSCREEN 9\nFOR I = 0 TO 15: P(I) = -1: NEXT\n" +
				"PALETTE USING P\nPRINT \"a \";\nPALETTE USING P(0)\nPRINT \"b \";\nPALETTE USING P(1)\nPRINT \"c \";\nPALETTE USING S%()\n" +
				"SCREEN 13\nPALETTE USING L&()\nPALETTE USING L&(1,0)\nPRINT \"ok\"\n" + handler},
	}))
}

func TestPaletteUsingErrors(t *testing.T) {
	for src, want := range map[string]string{
		"PRINT 1\nPALETTE USING A$()\n": "line 2: PALETTE USING requires a numeric array",
		"PRINT 1\nPALETTE USING 5\n":    "line 2: PALETTE USING requires a numeric array",
	} {
		_, parseErrs, semErrs, err := transpile(src)
		if len(parseErrs) > 0 || len(semErrs) > 0 {
			t.Fatalf("%q: %v, %v", src, parseErrs, semErrs)
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want %q", src, err, want)
		}
	}
}
