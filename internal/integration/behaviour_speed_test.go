package integration

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestBehaviourSpeed checks results at the limits of the short forms of integer
// arithmetic, and the order of the output of PRINT, which writes its text at once.
func TestBehaviourSpeed(t *testing.T) {
	const report = "\nEND\nH:\nPRINT \"E\"; ERR\nRESUME NEXT\n"
	runBehaviour(t, []behaviourCase{
		{name: "integer_store_limits", exact: true, vmSkip: vmNoOnError,
			src:  "DEFINT A-Z\nON ERROR GOTO H\nA = 32767\nA = A + 1\nPRINT A\nB = -32767\nB = B - 1\nPRINT B\nB = B - 1\nPRINT B\nA = A * 2 - 32767\nPRINT A" + report,
			want: "E 6 \n 32767 \n-32768 \nE 6 \n-32768 \n 32767 \n"},
		{name: "long_store_limits", exact: true, vmSkip: vmNoOnError,
			src:  "ON ERROR GOTO H\nL& = 2147483647\nL& = L& + 1\nPRINT L&\nL& = -L& - 1\nPRINT L&\nL& = -L&\nPRINT L&" + report,
			want: "E 6 \n 2147483647 \n-2147483648 \nE 6 \n-2147483648 \n"},
		{name: "mod_and_idiv", exact: true,
			src:  "A% = -17: B% = 5: L& = 2147483647\nPRINT A% MOD B%; A% \\ B%; A% MOD 5; A% \\ 5; A% MOD -5; A% \\ -5\nPRINT L& MOD 32768; L& \\ 65536; 7.5 MOD 5; 6.5 \\ 2; A% MOD 4.6\nC% = L& MOD 1000: PRINT C%\nC% = -32768: PRINT C% \\ -1; C% \\ 2; C% MOD -1\n",
			want: "-2 -3 -2 -3 -2  3 \n 32767  32767  3  3 -2 \n 647 \n 32768 -16384  0 \n"},
		{name: "mod_and_idiv_errors", exact: true, vmSkip: vmNoOnError,
			src:  "ON ERROR GOTO H\nL& = 2147483647\nZ% = 0\nX& = 5 MOD Z%\nX& = L& \\ Z%\nX& = L& MOD 0\nX& = (L& + 1) MOD 7\nX& = 7 \\ (L& + 1)\nX& = L& MOD 3000000000\nX% = L& \\ 2\nX% = -32768\nX% = X% \\ -1\nPRINT X&; X%" + report,
			want: "E 11 \nE 11 \nE 11 \nE 6 \nE 6 \nE 6 \nE 6 \nE 6 \n 0 -32768 \n"},
		{name: "single_subscript", exact: true, vmSkip: vmNoOnError,
			src:  "ON ERROR GOTO H\nDIM A(5)\nFOR I = 0 TO 5\nA(I) = I\nNEXT I\nPRINT A(2.5); A(3.5); A(-.5); A(4.4)\nX = 1E10\nPRINT \"x\"; A(X); \"y\"\nPRINT \"z\"; A(5.6); \"y\"\nPRINT" + report,
			want: " 2  4  0  4 \nxE 6 \nzE 9 \n\n"},
		{name: "print_and_calls", exact: true,
			src:  "PRINT \"a\"; \"b\"; F(1); \"c\"; F(2), \"d\"\nEND\nFUNCTION F (N)\nPRINT \"[\"; N; \"]\";\nF = N * 10\nEND FUNCTION\n",
			want: "ab[ 1 ] 10 c[ 2 ] 20        d\n"},
		{name: "print_and_input_in_call", exact: true, stdin: "7\n",
			src:  "PRINT \"a\"; F(1); \"b\"\nEND\nFUNCTION F (N)\nINPUT \"n\", M\nF = M + N\nEND FUNCTION\n",
			want: "an 8 b\n"},
		{name: "end_in_call", exact: true,
			src:  "PRINT \"a\"; 1; F(1); \"b\"\nEND\nFUNCTION F (N)\nPRINT \"in\"\nEND\nEND FUNCTION\n",
			want: "a 1 in\n"},
		{name: "resume_label_from_print", exact: true, vmSkip: vmNoOnError,
			src:  "ON ERROR GOTO H\nZ = 0\nPRINT \"a\"; 1 / Z; \"b\"\nPRINT \"never\"\nL: PRINT \"c\"; \"d\"\nEND\nH: RESUME L\n",
			want: "acd\n"},
	})
}

// PRINT text and the message of the error that interrupts it keep their order
// when stdout and stderr are the same pipe.
func TestPrintAndErrorShareAPipe(t *testing.T) {
	bin := buildBasic(t, "DIM A(3)\nI = 9\nPRINT \"first\"; 1\nPRINT \"second\"; 2; A(I); \"never\"\n")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Error("the program ended without an error")
	}
	if got, want := string(out), "first 1 \nsecond 2 Error 9: Subscript out of range\n"; got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
