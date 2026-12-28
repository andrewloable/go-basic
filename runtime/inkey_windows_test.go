package runtime

import (
	"os"
	"syscall"
	"testing"
	"time"
)

func TestNextKeySkipsOtherEvents(t *testing.T) {
	key := func(down int32, scan, char uint16) inputRecord {
		return inputRecord{EventType: keyEventType, KeyDown: down, VirtualScanCode: scan, UnicodeChar: char}
	}
	events := []inputRecord{
		{EventType: 0x0010}, // focus
		{EventType: 0x0002}, // mouse
		key(0, 0x1C, 13),    // Enter released
		key(1, 0x2A, 0),     // Shift
		key(1, 0x1E, 'A'),   //
		key(0, 0x1E, 'A'),   //
		key(1, 0x48, 0),     // Up arrow
		key(1, 0x1C, 13),    // Enter
		key(0, 0x1C, 13),    //
		{EventType: 0x0004}, // window size
		key(1, 0x03, 'é'),
	}
	read := func() (rec inputRecord, ok bool) {
		if len(events) == 0 {
			return rec, false
		}
		rec, events = events[0], events[1:]
		return rec, true
	}
	for _, want := range []string{"A", "\x00\x48", "\r", "\x82", ""} {
		if got := keyChar(nextKey(read)); got != want {
			t.Errorf("key %q, want %q", got, want)
		}
	}
}

func TestKeysWithModifiers(t *testing.T) {
	const shift, ctrl, alt, altGr, numLock = 0x10, 0x08, 0x02, 0x09, 0x20
	for _, tc := range []struct {
		scan, char uint16
		state      uint32
		want       string
	}{
		{0x57, 0, 0, "\x00\x85"}, // F11
		{0x58, 0, shift, "\x00\x88"},
		{0x3B, 0, numLock, "\x00\x3B"}, // F1
		{0x3B, 0, shift, "\x00\x54"},
		{0x3B, 0, ctrl, "\x00\x5E"},
		{0x44, 0, alt, "\x00\x71"},
		{0x4B, 0, ctrl, "\x00\x73"}, // Left
		{0x47, 0, ctrl, "\x00\x77"},
		{0x4B, 0, shift, "\x00\x4B"},
		{0x0F, '\t', shift, "\x00\x0F"},
		{0x0F, '\t', 0, "\t"},
		{0x2D, 'x', alt, "\x00\x2D"}, // Alt+X
		{0x02, '1', alt, "\x00\x78"},
		{0x10, '@', altGr, "@"},
		{0x2D, 0x18, ctrl, "\x18"},
		{0x1D, 0, ctrl, ""}, // Ctrl alone
		{0x38, 0, alt, ""},
	} {
		rec := inputRecord{EventType: keyEventType, KeyDown: 1, VirtualScanCode: tc.scan, UnicodeChar: tc.char, ControlKeyState: tc.state}
		if got := eventKey(rec); got != tc.want {
			t.Errorf("scan code %#x, state %#x: %q, want %q", tc.scan, tc.state, got, tc.want)
		}
	}
}

func TestWindowsErrorCodes(t *testing.T) {
	for errno, want := range map[syscall.Errno]int{112: 61, 123: 64, 32: 70, 17: 74, 267: 76, 2: 53, 5: 70, 80: 58} {
		if got := ErrorCode(&os.PathError{Op: "open", Path: "x", Err: errno}); got != want {
			t.Errorf("Windows error %d: ERR %d, want %d", errno, got, want)
		}
	}
}

func TestPollClock(t *testing.T) {
	start := pollClock()
	time.Sleep(20 * time.Millisecond)
	if d := pollClock() - start; d < 15*time.Millisecond || d > 2*time.Second {
		t.Errorf("20 ms are %v", d)
	}
}
