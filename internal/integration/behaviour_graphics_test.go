package integration

import "testing"

func TestBehaviourGraphics(t *testing.T) {
	runBehaviour(t, skipVM(vmNoGraphics, []behaviourCase{
		{name: "view_point", want: "3",
			src: "SCREEN 9\nVIEW (10,10)-(50,50)\nPSET (5,5), 3\nPRINT POINT(5,5)\n"},
		{name: "view_reset", want: "3 3 -1",
			src: "SCREEN 9\nVIEW SCREEN (10,10)-(50,50), 1, 2\nPSET (15,15), 3: PSET (200,200), 3\nA = POINT(200,200)\n" +
				"VIEW\nPSET (200,200), 3\nPRINT POINT(15,15); POINT(200,200); A\n"},
		{name: "line_from_last", want: "2 0",
			src: "SCREEN 9\nPSET (50,50), 1\nLINE -(60,60), 2\nPRINT POINT(55,55); POINT(5,5)\n"},
		{name: "pset_step", want: "2",
			src: "SCREEN 9\nPSET (10,10), 1\nPSET STEP (5,5), 2\nPRINT POINT(15,15)\n"},
		{name: "line_step", want: "3",
			src: "SCREEN 9\nLINE (1,1)-STEP(4,4), 3\nPRINT POINT(5,5)\n"},
		{name: "line_step_both", want: "3 4 1",
			src: "SCREEN 9\nX% = 10\nPSET (X%,X%), 1\nLINE STEP(X%,0)-STEP(0,5), 3\nLINE -STEP(5,0), 4\n" +
				"PRINT POINT(20,12); POINT(23,15); POINT(10,10)\n"},
		{name: "circle_paint_step", want: "4 5",
			src: "SCREEN 9\nPSET (100,100), 1\nCIRCLE STEP (3,3), 4, 4\nPAINT STEP (0,0), 5, 4\n" +
				"PRINT POINT(107,103); POINT(104,103)\n"},
		{name: "window", want: "3 0 639",
			src: "SCREEN 9\nWINDOW (0,0)-(1,1)\nPSET (0.5, 0.5), 3\nPRINT POINT(0.5, 0.5); PMAP(0, 0); PMAP(1, 0)\n"},
		{name: "window_off", want: "7 0 0",
			src: "SCREEN 9\nWINDOW SCREEN (0,0)-(1,1)\nA = PMAP(0, 1)\nWINDOW\nN% = 7\nPRINT PMAP(N%, 0); A; POINT(1,1)\n"},
	}))
}
