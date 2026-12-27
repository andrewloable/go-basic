package runtime

import "testing"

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
