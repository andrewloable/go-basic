package runtime

import (
	"os"
	"regexp"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Timer
// ---------------------------------------------------------------------------

func TestTimer(t *testing.T) {
	v := Timer()
	if v < 0 {
		t.Errorf("Timer() = %g, want >= 0", v)
	}
	// Seconds since midnight should be < 86400.
	if v >= 86400 {
		t.Errorf("Timer() = %g, want < 86400", v)
	}
}

// ---------------------------------------------------------------------------
// DateStr
// ---------------------------------------------------------------------------

func TestDateStr(t *testing.T) {
	got := DateStr()
	// Should match MM-DD-YYYY format.
	matched, err := regexp.MatchString(`^\d{2}-\d{2}-\d{4}$`, got)
	if err != nil {
		t.Fatalf("regex error: %v", err)
	}
	if !matched {
		t.Errorf("DateStr() = %q, want MM-DD-YYYY format", got)
	}
}

// ---------------------------------------------------------------------------
// TimeStr
// ---------------------------------------------------------------------------

func TestTimeStr(t *testing.T) {
	got := TimeStr()
	// Should match HH:MM:SS format.
	matched, err := regexp.MatchString(`^\d{2}:\d{2}:\d{2}$`, got)
	if err != nil {
		t.Fatalf("regex error: %v", err)
	}
	if !matched {
		t.Errorf("TimeStr() = %q, want HH:MM:SS format", got)
	}
}

// ---------------------------------------------------------------------------
// CommandStr
// ---------------------------------------------------------------------------

func TestCommandStr(t *testing.T) {
	args := os.Args
	defer func() { os.Args = args }()
	for _, tc := range []struct {
		args []string
		want string
	}{{nil, ""}, {[]string{"prog"}, ""}, {[]string{"prog", "/x", "File.txt"}, "/x File.txt"}} {
		os.Args = tc.args
		if got := CommandStr(); got != tc.want {
			t.Errorf("CommandStr() with %q = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// ---------------------------------------------------------------------------
// EnvironGet
// ---------------------------------------------------------------------------

func TestEnvironGet(t *testing.T) {
	const key = "GO_BASIC_TEST_ENV_VAR_12345"
	t.Setenv(key, "test_value")
	if got := EnvironGet(key); got != "test_value" {
		t.Errorf("EnvironGet = %q, want %q", got, "test_value")
	}
}

func TestEnvironGetNonExistent(t *testing.T) {
	got := EnvironGet("THIS_VARIABLE_SHOULD_NOT_EXIST_XYZ")
	if got != "" {
		t.Errorf("EnvironGet for nonexistent = %q, want empty", got)
	}
}

// ---------------------------------------------------------------------------
// Delay (just test it does not panic for zero/negative)
// ---------------------------------------------------------------------------

func TestDelayZero(t *testing.T) {
	Delay(0)
}

func TestDelayNegative(t *testing.T) {
	Delay(-1)
}

// ---------------------------------------------------------------------------
// Fre / Peek
// ---------------------------------------------------------------------------

func TestFreReturnsPositive(t *testing.T) {
	got := Fre(0)
	if got <= 0 {
		t.Errorf("Fre(0) = %g, want > 0", got)
	}
}

func TestPeekReturnsZero(t *testing.T) {
	got := Peek(0)
	if got != 0 {
		t.Errorf("Peek(0) = %g, want 0", got)
	}
}

// ---------------------------------------------------------------------------
// Shell
// ---------------------------------------------------------------------------

func TestShellEmpty(t *testing.T) {
	// Shell("") should return nil immediately without running any command.
	err := Shell("")
	if err != nil {
		t.Errorf("Shell(\"\") = %v, want nil", err)
	}
}

func TestShellEcho(t *testing.T) {
	// "exit" is built into both /bin/sh and cmd.exe.
	err := Shell("exit 0")
	if err != nil {
		t.Errorf("Shell(\"exit 0\") = %v, want nil", err)
	}
}

func TestShellFail(t *testing.T) {
	// Run a command that exits non-zero to verify errors propagate.
	err := Shell("exit 1")
	if err == nil {
		t.Error("Shell(\"exit 1\") = nil, want non-nil error")
	}
}

// A loop that polls TIMER must not use a whole core.
func TestTimerPausesWhenPolled(t *testing.T) {
	start, calls := time.Now(), 0
	for time.Since(start) < 50*time.Millisecond {
		Timer()
		calls++
	}
	if calls > 200 {
		t.Errorf("%d calls of Timer in 50ms, want at most 200", calls)
	}
}
