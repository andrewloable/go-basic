package integration

import "testing"

// Loops that compute must not sleep; loops that poll must still end.
func TestBehaviourYield(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "loop_fast", src: "T = TIMER\nI = 0\nWHILE I < 2000\nI = I + 1\nWEND\nIF TIMER - T > 1 THEN PRINT \"slow\" ELSE PRINT \"fast\"\n", want: "fast"},
		{name: "loop_fast_do", src: "T = TIMER\nI = 0\nDO\nI = I + 1\nLOOP UNTIL I >= 2000\nDO WHILE I < 4000\nI = I + 1\nLOOP\nDO\nI = I + 1\nIF I > 6000 THEN EXIT DO\nLOOP\nIF TIMER - T > 1 THEN PRINT \"slow\" ELSE PRINT \"fast\"\n", want: "fast"},
		{name: "loop_polling_timer", src: "T = TIMER\nDO\nLOOP UNTIL TIMER - T > 0.05\nPRINT \"ok\"\n", want: "ok"},
	})
}
