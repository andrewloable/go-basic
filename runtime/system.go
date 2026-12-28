// system.go — System-level built-ins for the BASIC runtime.
//
// # Compiler Design Note: Mapping OS Calls to a New Platform
//
// Turbo BASIC ran on MS-DOS and interacted with the OS through DOS interrupts
// and BIOS calls. Many of these operations have direct equivalents in Go's
// standard library, but some (PEEK/POKE, memory segment access) have no
// meaningful translation to a modern OS.
//
// The pattern used here is:
//
//   - For functions with a clear modern equivalent (TIMER, DATE$, TIME$,
//     SHELL, ENVIRON$), wrap the Go standard library call directly.
//   - For PEEK, which accessed DOS-specific hardware memory, provide a stub
//     that returns a safe neutral value. This keeps the generated program
//     compilable even if the BASIC source used PEEK for hardware tricks that
//     cannot run on a modern OS. For POKE the generated code only evaluates
//     the two operands.
//   - For functions with no equivalent (FRE — heap space query), return a
//     plausible constant so programs that check available memory do not fail.
//
// This "stub with documentation" strategy is a common approach in emulation and
// cross-compilation: preserve the API surface so the generated code compiles,
// but acknowledge that the semantics cannot be faithfully reproduced.

package runtime

import (
	"fmt"
	"math"
	"os"
	goruntime "runtime"
	"strings"
	"sync/atomic"
	"time"
)

// timerPollGap is the longest time between two calls of polledTime that counts as
// polling.
const timerPollGap = 50 * time.Microsecond

// lastTimerCall is the time of the last call of polledTime by pollClock. That clock is
// monotonic: setting the system clock does not disturb it.
var (
	programStart  = time.Now()
	lastTimerCall atomic.Int64
)

// polledTime returns the current time for TIMER, TIME$ and DATE$. A call that
// follows the previous one within timerPollGap comes from a loop that waits for
// the clock; it pauses first, so that the loop does not use a whole processor
// core.
func polledTime() time.Time {
	if pollClock()-time.Duration(lastTimerCall.Load()) < timerPollGap {
		LoopYield()
	}
	lastTimerCall.Store(int64(pollClock()))
	return time.Now()
}

// Timer returns the number of seconds elapsed since midnight as a float64.
// BASIC: TIMER — on DOS this read the BIOS tick counter (18.2 ticks/second)
// and divided by 18.2. The result changes in the same steps here, because games
// wait for the next one: T = TIMER: WHILE TIMER = T: WEND.
func Timer() float64 {
	now := polledTime()
	seconds := float64(now.Hour()*3600+now.Minute()*60+now.Second()) + float64(now.Nanosecond())/1e9 // also when the clocks change
	const tick = 65536.0 / 1193180                                                                   // seconds
	// A SINGLE, so that the value is equal to a variable that holds it.
	return float64(float32(math.Floor(seconds/tick) * tick))
}

// Delay pauses execution for the given number of seconds (Turbo BASIC extension).
func Delay(seconds float64) {
	if seconds <= 0 {
		return
	}
	time.Sleep(time.Duration(seconds * float64(time.Second)))
}

// Sleep implements SLEEP seconds: it waits until the time is over or the user
// presses a key. SLEEP 0 waits for a key, like SLEEP alone. The key stays in the
// buffer for INKEY$ and INPUT.
func Sleep(seconds float64) {
	if seconds < 0 {
		return
	}
	var pressed func() bool
	switch {
	case IsGraphicsWindowOpen():
		if len(gfxKeyBuf) == cap(gfxKeyBuf) {
			<-gfxKeyBuf // room for the new key
		}
		n := len(gfxKeyBuf)
		pressed = func() bool {
			if len(gfxKeyBuf) == n {
				return false
			}
			seenScreen = screenSum()
			return true
		}
	case !IsGraphicsMode() && openLine():
		defer keySignals(true)
		more := newKey()
		pressed = func() bool { return more() || terminalGone() }
	default: // no key can come
		Delay(seconds)
		return
	}
	for begin := time.Now(); !pressed(); {
		pause := 10 * time.Millisecond
		if seconds > 0 {
			left := seconds - time.Since(begin).Seconds()
			if left <= 0 {
				return
			}
			pause = min(pause, time.Duration(left*1e9)+1)
		}
		time.Sleep(pause)
	}
}

// SleepKey implements SLEEP without an argument.
func SleepKey() { Sleep(0) }

// LoopYield pauses for 1 ms, to keep a loop that only waits from using a whole
// processor core. Inkey and polledTime call it when a program polls them, and the
// generator puts it into an empty DO or WHILE loop. Loops that compute must not call it.
func LoopYield() {
	time.Sleep(time.Millisecond)
}

// DateStr returns the current date as "MM-DD-YYYY" (BASIC's DATE$).
func DateStr() string {
	return polledTime().Format("01-02-2006")
}

// TimeStr returns the current time as "HH:MM:SS" (BASIC's TIME$).
func TimeStr() string {
	return polledTime().Format("15:04:05")
}

// CommandStr returns the command-line arguments as a single string (BASIC's COMMAND$).
// Arguments are joined with spaces. Their case is not changed: file names can depend on it.
func CommandStr() string {
	if len(os.Args) <= 1 {
		return ""
	}
	return strings.Join(os.Args[1:], " ")
}

// EnvironGet reads an environment variable (BASIC's ENVIRON$).
func EnvironGet(name string) string {
	return os.Getenv(name)
}

// Shell executes a system command and waits for completion (BASIC's SHELL).
func Shell(command string) error {
	if command == "" {
		return nil
	}
	cmd := shellCommand(cp437ToUTF8(command)) // the shell of the platform
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	err := cmd.Run()
	syncText() // its output comes before the next PRINT
	if tb := TextBuf.Load(); tb != nil && IsTextWriterActive() {
		tb.mu.Lock()
		Out.row, Out.col = tb.CursorR, min(tb.CursorC, tb.Cols-1)
		tb.mu.Unlock()
	}
	return err
}

// Fre returns an estimate of available memory (BASIC's FRE function).
// BASIC: FRE(0) or FRE("") — on DOS this returned the number of free bytes in the
// BASIC heap or string space. Go's garbage collector manages memory automatically,
// so we report approximate free heap memory from runtime.MemStats.
func Fre(_ float64) float64 {
	var m goruntime.MemStats
	goruntime.ReadMemStats(&m)
	// Approximate free memory: total system memory minus heap in use.
	free := m.Sys - m.HeapInuse
	// Cap to a reasonable range for BASIC programs (max ~2GB).
	const maxFree = 2 * 1024 * 1024 * 1024 // 2 GB
	if free > maxFree {
		free = maxFree
	}
	return float64(free)
}

// Peek reads a byte from a DOS memory address — stub that always returns 0.
//
// BASIC: PEEK(address) — in DOS BASIC, memory was a flat 20-bit address space
// shared between the OS, the BASIC interpreter, and hardware registers. Common
// uses included reading the keyboard buffer (segment 0x40), checking video
// memory, or probing BIOS data areas.
//
// In a modern OS process, the address space is virtual and protected. There is
// no meaningful way to access arbitrary addresses, so this function returns 0.
// BASIC programs that use PEEK only for timing or display detection will still
// compile; programs that critically depend on specific hardware memory layouts
// will need manual porting.
func Peek(addr float64) float64 {
	peekPokeWarnOnce()
	return 0
}

// NoDevice is PEN, STICK and STRIG: there is no light pen and no joystick.
func NoDevice(n float64) float64 { return 0 }

var peekPokeWarned bool

// peekPokeWarnOnce prints a one-time warning to stderr when GOBASIC_PEEK_WARN=1.
func peekPokeWarnOnce() {
	if peekPokeWarned {
		return
	}
	peekPokeWarned = true
	if os.Getenv("GOBASIC_PEEK_WARN") == "1" {
		fmt.Fprintln(os.Stderr, "Warning: PEEK/POKE — DOS memory access is not available in transpiled code. These calls are no-ops.")
	}
}
