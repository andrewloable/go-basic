package integration

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestBehaviourGfx3(t *testing.T) {
	runBehaviour(t, skipVM(vmNoGraphics, []behaviourCase{
		{name: "gfx3_draw", want: "0 0 110 87 57 60 6",
			src: "SCREEN 9\nPSET (100,100), 0\nDRAW \"U10\"\nPRINT POINT(100,95); POINT(100,89);\n" +
				"DRAW \"BM100,100 S4 R10\": PRINT POINT(0);\nDRAW \"BM100,100 A1 U10 A0\": PRINT POINT(0);\n" +
				"DRAW \"BM 50 , 60 R 7\": PRINT POINT(0); POINT(1);\n" +
				"DRAW \"BM200,200 C2 R20 D20 L20 U20 BF5 P6,2\": PRINT POINT(210,210)\n"},
		{name: "gfx3_circle_aspect", want: "1 1 0 0",
			src: "SCREEN 9\nCIRCLE (100,100),50,1,,,2\nPRINT POINT(100,50); POINT(125,100); POINT(150,100); POINT(100,0)\n"},
		{name: "gfx3_line_style", want: "0111100001111000011110 00111100 1",
			src: "SCREEN 9\nLINE (0,0)-(20,0),1,,&HF0F0\nFOR X = 0 TO 21: PRINT CHR$(48 + POINT(X,0));: NEXT\nPRINT \" \";\n" +
				"S& = 61680\nLINE (0,10)-STEP(30,30),1,B,S&\nFOR X = 0 TO 7: PRINT CHR$(48 + POINT(X,10));: NEXT\n" +
				"LINE (0,50)-(9,59),1,BF,0\nPRINT POINT(5,55)\n"},
		{name: "gfx3_sprite_2d", want: "3 3 3 5",
			src: "SCREEN 9\nPSET (1,1), 3\nDIM A(3,50), B%(1 TO 4, 0 TO 20)\nGET (0,0)-(3,3),A\nPUT (20,20),A,PSET\n" +
				"GET (0,0)-(3,3),A(0,20)\nPUT (30,30),A(0,20),PSET\nB%(4,20) = 5\nGET (0,0)-(3,3),B%(1,3)\nPUT (40,40),B%(1,3),PSET\n" +
				"PRINT POINT(21,21); POINT(31,31); POINT(41,41); B%(4,20)\n"},
		{name: "gfx3_sprite_2d_param", want: "3",
			src: "SCREEN 9\nPSET (1,1), 3\nDIM A%(3,50)\nCALL S(A%())\nPUT (20,20),A%,PSET\nPRINT POINT(21,21)\n" +
				"SUB S(P%())\nP%(0,0) = 0\nGET (0,0)-(3,3),P%\nEND SUB\n"},
		{name: "gfx3_errors", want: "5 7 5 5 9",
			src: "ON ERROR GOTO H\nSCREEN 9\nDIM T(1), U(1,1)\nT(1) = 7\nGET (0,0)-(20,20),T\nPRINT T(1);\n" +
				"GET (0,0)-(20,20),U\nVIEW (0,0)-(700,10)\nPUT (0,0),U(5,0)\nEND\nH: PRINT ERR;: RESUME NEXT\n"},
		{name: "gfx3_color_too_high", want: "15 15 1",
			src: "SCREEN 9\nPSET (1,1), 20\nLINE (5,5)-(9,9), 20\nPRINT POINT(1,1); POINT(6,6);\nSCREEN 2\nPSET (1,1), 3\nPRINT POINT(1,1)\n"},
		{name: "gfx3_palette", want: "ok 5",
			src: "ON ERROR GOTO H\nSCREEN 13\nPALETTE 1, 63 + 256 * 63 + 65536 * 63\nPALETTE\nPRINT \"ok\";\nPALETTE 1, 100\nEND\nH: PRINT ERR: RESUME NEXT\n"},
	}))
	runBehaviour(t, []behaviourCase{
		{name: "gfx3_beep_is_mute", exact: true, want: "a\n", src: "BEEP\nPRINT \"a\"\n"},
		// The condition does the work: such a loop must not pause.
		{name: "gfx3_empty_loop_fast", want: "fast",
			src: "DIM SHARED N AS LONG\nT = TIMER\nWHILE F(1) < 3000\nWEND\nDO\nLOOP UNTIL F(1) > 6000\n" +
				"IF TIMER - T > 1 THEN PRINT \"slow\" ELSE PRINT \"fast\"\nFUNCTION F(X)\nN = N + X\nF = N\nEND FUNCTION\n"},
	})
}

// A loop that only waits uses little processor time.
func TestWaitingLoopsAreIdle(t *testing.T) {
	for name, src := range map[string]string{
		"time":     "DO\nT$ = TIME$: DO: LOOP UNTIL TIME$ <> T$\nLOOP\n",
		"time_do":  "DO\nT$ = TIME$\nLOOP\n",
		"until":    "DO: LOOP UNTIL Q\n",
		"while":    "WHILE 1: WEND\n",
		"numbered": "10 WHILE 1\n20 WEND\n",
	} {
		t.Run(name, func(t *testing.T) {
			bin := buildBasic(t, src)
			ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin)
			cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS=1")
			cmd.Run() // killed at the end of the time
			if ctx.Err() == nil {
				t.Fatal("the program ended")
			}
			if used := cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime(); used > 700*time.Millisecond {
				t.Errorf("used %v of processor time in 1.5 s", used)
			}
		})
	}
}
