package sound

import (
	"bytes"
	"testing"
	"time"

	rt "github.com/andrewloable/go-basic/runtime"
)

// Tests are headless: the package is registered, but it opens no audio device.
func TestHeadlessIsMute(t *testing.T) {
	rt.SoundBackend(440, 0.01)
	if player != nil || len(tones.pcm) > 0 {
		t.Error("the audio device was opened")
	}
}

// The tones keep their pauses, also if the device starts late, and never overlap.
func TestQueue(t *testing.T) {
	const rate = 1000 // bytes per second
	at := func(ms int) time.Time { return time.Unix(100, 0).Add(time.Duration(ms) * time.Millisecond) }
	check := func(q *queue, want ...byte) {
		t.Helper()
		p := bytes.Repeat([]byte{9}, len(want))
		if n, err := q.Read(p); n != len(p) || err != nil || !bytes.Equal(p, want) {
			t.Errorf("%v, %d, %v, want %v", p, n, err, want)
		}
	}
	var q queue
	q.add([]byte{1, 2}, at(0), rate)
	q.add([]byte{3, 4}, at(4), rate) // 2 ms after the end of the first
	q.add([]byte{5, 6}, at(5), rate) // too early: directly after it
	check(&q, 1, 2, 0)
	check(&q, 0, 3, 4, 5, 6, 0, 0)

	// The device has read 10 bytes. The next tone starts after them, and the one
	// after that keeps its distance.
	q.add([]byte{7, 8}, at(6), rate)
	q.add([]byte{9, 9}, at(10), rate)
	check(&q, 7, 8, 0, 0, 9, 9, 0, 0)

	// The device stops for a minute: the next tone does not wait that long.
	q.add([]byte{1, 1}, at(60000), rate)
	q.add([]byte{2, 2}, at(60004), rate)
	check(&q, 1, 1, 0, 0, 2, 2, 0)
}
