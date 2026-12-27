package integration

import (
	"strings"
	"testing"
)

const convRound = "X = 2.7\nA% = X\nPRINT A%\nPRINT 7.6 \\ 2; 7.6 MOD 3\n" +
	"FOR I% = 32766 TO 32767\nC% = C% + 1\nIF C% > 5 THEN\nPRINT \"INFINITE\"\nEND\nEND IF\nNEXT I%\nPRINT \"done\"\n"

func TestBehaviourNumeric(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "conv_round", want: "3 4 2 done", src: convRound},
		{name: "conv_literal", want: "3", src: "A% = 2.7\nPRINT A%\n"},
		{name: "conv_half_even", want: "2 4", src: "A% = 2.5\nB% = 3.5\nPRINT A%; B%\n"},
		{name: "conv_long", want: "32768", src: "A& = 32767\nA& = A& + 1\nPRINT A&\n"},
		{name: "conv_negative", want: "-32768 -3 -2", src: "A% = -32768\nB% = -2.7\nC% = -2.5\nPRINT A%; B%; C%\n"},
		{name: "conv_as_integer", want: "3 3 3", src: "DIM A AS INTEGER, B(2) AS INTEGER, C(1,1) AS LONG\nX# = 2.7\nA = X#\nB(1) = X#\nC(1,1) = 2.7\nPRINT A; B(1); C(1,1)\n"},
		{name: "conv_record_field", want: "3 4.5", src: "TYPE T\nN AS INTEGER\nEND TYPE\nDIM P(2) AS T\nX = 2.7\nP(1).N = X\nPRINT P(1).N; P(1).N + 1.5\n"},
		{name: "conv_const", want: "3 3", src: "CONST K% = 2.7\nPRINT K%\nCALL S\nSUB S\nCONST L% = 2.7\nPRINT L%\nEND SUB\n"},
		{name: "conv_function", want: "3 3 4", src: "DEF FNA%(X) = X\nPRINT F%(2.7); FNA%(2.7)\nCALL S(3.5)\nFUNCTION F%(X)\nF% = X\nEND FUNCTION\nSUB S(BYVAL N%)\nPRINT N%\nEND SUB\n"},
		{name: "conv_param_temp", want: "4", src: "CALL S(2.7)\nSUB S(N%)\nN% = N% + 1\nPRINT N%\nEND SUB\n"},
		{name: "conv_mki", want: "3 70000", src: "PRINT CVI(MKI$(2.7)); CVL(MKL$(70000))\n"},
		{name: "mul_no_wrap", want: "90000", src: "A% = 300\nB% = 300\nC& = A% * B%\nPRINT C&\n"},
		{name: "add_no_wrap", want: "65534 32768 -65536", src: "A% = 32767\nB% = -32768\nPRINT A% + A%; -B%; B% + B%\n"},
		{name: "long_literal", want: "100005 100005 yes", src: "I% = 5\nPRINT I% + 100000; 100000 + I%\nIF I% < 100000 THEN PRINT \"yes\"\n"},
		{name: "int_and_long_result", want: "yes 4000000000 .5", src: "A& = 2000000000\nB% = 2\nIF A& * B% > A& THEN PRINT \"yes\"\nX# = A& * B%\nPRINT USING \"##########\"; X#\nPRINT 1 / B%\n"},
		{name: "huge_product", want: "positive", src: "A& = 2000000000\nIF A& * A& * A& > 0 THEN PRINT \"positive\"\n"},
		{name: "mixed_arithmetic", want: "7.5 4.5 3", src: "A% = 2\nB& = 3\nX = 1.5\nPRINT (A% + B&) * X; (A% + 1) * X; (A% * B&) / 2\n"},
		{name: "idiv_mod_variables", want: "4 2 -1", src: "X = 7.6\nA% = -7\nPRINT X \\ 2; X MOD 3; A% MOD 3\n"},
		{name: "idiv_half", want: "4", src: "PRINT 7.5 \\ 2\n"},
		{name: "logical_round", want: "0 3 -4 1", src: "X = 2.7\nPRINT 2.5 AND 1; X OR 1; NOT X; X XOR 1.5 + .4\n"},
		{name: "incr_mixed", want: ".5 3 4 1.25 2", src: "INCR X, 1/2\nI% = 1\nS! = 1.6\nINCR I%, S!\nPRINT X; I%\nD# = 2.4\nINCR S!, D#\nPRINT S!\nY = 2.5\nDECR Y, D# - 1.15\nPRINT Y\nDECR I%\nPRINT I%\n"},
		{name: "incr_index_once", want: "1 1 5", src: "DIM A%(5)\nINCR A%(F(1)), 5\nPRINT N; A%(1) / 5; A%(1)\nFUNCTION F(X)\nSHARED N\nN = N + 1\nF = X\nEND FUNCTION\n"},
		{name: "for_down_long", want: "2 done", src: "FOR I& = -2147483647 TO -2147483648 STEP -1\nC = C + 1\nNEXT\nPRINT C; \"done\"\n"},
		{name: "for_step_large", want: "0 20000 done", src: "FOR I% = 0 TO 32767 STEP 20000\nPRINT I%\nNEXT\nPRINT \"done\"\n"},
		{name: "for_exit_nested", want: "2 1 2 1", src: "FOR I% = 1 TO 2\nFOR J% = 1 TO 5\nIF J% = 2 THEN EXIT FOR\nNEXT J%\nPRINT J%; J% - 1\nNEXT I%\n"},
		{name: "val_radix", want: "255 8 5 -1", src: "PRINT VAL(\"&HFF\"); VAL(\"&O10\"); VAL(\"&B101\"); VAL(\"&hffff\")\n"},
		{name: "input_radix", want: "? 255", stdin: "&HFF\n", src: "INPUT A%\nPRINT A%\n"},
	})
}

func TestBehaviourOverflow(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"add", "A% = 32767\nA% = A% + 1\n", "Overflow"},
		{"literal", "A% = 40000\n", "Overflow"},
		{"long", "A& = 2147483647\nA& = A& + 1\n", "Overflow"},
		{"incr", "A% = 32767\nINCR A%\n", "Overflow"},
		{"idiv_zero", "PRINT 1 \\ 0.4\n", "Division by zero"},
		{"mod_zero", "X = 0\nPRINT 1 MOD X\n", "Division by zero"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, stderr, code := execBasic(t, buildBasic(t, tc.src+"PRINT \"no error\"\n"), "")
			if code == 0 || !strings.Contains(stderr, tc.want) {
				t.Errorf("exit code %d, stderr %.300q, want %q", code, stderr, tc.want)
			}
		})
	}
}
