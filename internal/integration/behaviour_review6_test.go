package integration

import "testing"

// Programs that combine the graphics statements of review batch 6.
func TestBehaviourReview6(t *testing.T) {
	runBehaviour(t, skipVM(vmNoGraphics, []behaviourCase{
		// WINDOW inside VIEW, STEP after each statement, sprites, then CLS in the
		// viewport. POINT(0) is relative to the viewport while it is active.
		{name: "window_view_step_sprite_cls", want: "6 60 120 9 9 120 0 7 0 200",
			src: "SCREEN 9\nDIM S%(200)\nWINDOW (0,0)-(100,100)\nVIEW (100,100)-(300,300),,7\n" +
				"PSET (50,50),2\nLINE -STEP(10,10),3\nCIRCLE STEP(0,0),5,4\nPAINT STEP(0,0),6,4\n" +
				"A = POINT(60,60): B = POINT(2): C = POINT(0)\n" +
				"GET STEP(-2,2)-STEP(4,-4),S%\nPUT (0,100),S%,PRESET\nD = POINT(1,99)\n" +
				"WINDOW\nE = POINT(2,2): F = POINT(0)\nCLS\nG = POINT(120,80)\n" +
				"VIEW\nH = POINT(99,99): I = POINT(220,180)\n" +
				"PRINT A; B; C; D; E; F; G; H; I; POINT(0)\n"},
		// Trapped errors in and around drawing statements leave the viewport, the
		// last point and the framebuffer usable.
		{name: "trapped_errors_while_drawing", want: "9 113 13 9 0 16",
			src: "ON ERROR GOTO H\nSCREEN 13\nVIEW SCREEN (10,10)-(20,20)\nPSET (12,12), 5/Z\nPSET (12,12), 5\n" +
				"LINE STEP(1,1)-STEP(100,0), 9\nA = POINT(20,13): B = POINT(0): C = POINT(1)\nSCREEN 99\n" +
				"D = POINT(20,13)\nVIEW\nE = POINT(21,13)\nPRINT A; B; C; D; E; N%\nEND\n" +
				"H: R = ERR: N% = N% + R: RESUME NEXT\n"},
		// Everything partly or completely outside the viewport and the screen.
		{name: "clipping", want: "2 5 2 0 -1",
			src: "SCREEN 9\nDIM A%(200)\nPSET (-5,-5),1: PSET (700,400),2\nLINE (-50,-50)-(700,400),3\n" +
				"LINE (-20,-20)-(-10,900),4,B\nLINE (-20,340)-(900,900),5,BF\nCIRCLE (0,0),50,6\n" +
				"CIRCLE (639,349),60,7,.1,3\nCIRCLE (320,-10),30,8,,,.5\nPAINT (-1,-1),1\n" +
				"GET (-5,-5)-(5,5),A%\nPUT (-5,-5),A%,PSET\nPUT (636,346),A%,PSET\nDRAW \"BM-20,-20 C3 M700,500 U900\"\n" +
				"VIEW (100,100)-(120,120),1,2\nLINE (-50,10)-(50,10),4\nCIRCLE (10,10),40,5\nPAINT (0,0),6,4\n" +
				"PUT (18,18),A%,PRESET\nPAINT (-1,-1),7\nX = POINT(21,10)\nCLS\nVIEW\n" +
				"PRINT POINT(99,99); POINT(0,349); POINT(121,110); POINT(110,110); X\n"},
	}))
}
