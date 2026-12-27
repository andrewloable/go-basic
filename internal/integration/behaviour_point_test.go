package integration

import "testing"

func TestBehaviourPoint(t *testing.T) {
	runBehaviour(t, skipVM(vmNoGraphics, []behaviourCase{
		{name: "point_and_cls", want: "-1 10 20 4",
			src: "SCREEN 9\nPRINT POINT(-1, 5)\nPSET (10, 20), 3\nPRINT POINT(0); POINT(1)\n" +
				"PSET (300, 300), 4\nVIEW (0,0)-(50,50)\nCLS\nVIEW\nPRINT POINT(300,300)\n"},
		{name: "cls_0_clears_all", want: "0",
			src: "SCREEN 9\nPSET (300, 300), 4\nVIEW (0,0)-(50,50)\nCLS 0\nVIEW\nPRINT POINT(300,300)\n"},
		{name: "point_window", want: "639 0 1 1",
			src: "SCREEN 9\nWINDOW (0,0)-(1,1)\nPSET (1, 1), 3\nN% = 3\nPRINT POINT(0); POINT(1); POINT(2); POINT(N%)\n"},
		{name: "get_put_step", want: "5 5",
			src: "SCREEN 9\nDIM A&(100)\nX% = 1\nPSET (12,12), 5\nPSET (10,10), 1\nGET STEP (X%,1)-STEP(3,3), A&\n" +
				"PUT STEP (90,90), A&, PSET\nPRINT POINT(12,12); POINT(101,101)\n"},
	}))
}
