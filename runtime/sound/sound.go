// Package sound plays the tones of SOUND, PLAY and BEEP. It is the only package
// that uses Oto.
//
// The generated code of a program that uses sound imports it for its side
// effect: it registers the player with the runtime.
package sound

import (
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"

	rt "github.com/andrewloable/go-basic/runtime"
)

func init() { rt.RegisterSound(play, wait) }

// queue is the endless sound of the program: the tones one after the other, with
// silence between them. With one player for each tone, the end of a tone would mix
// with the start of the next.
type queue struct {
	mu    sync.Mutex
	pcm   []byte    // still to play
	end   int       // the length of the whole sound in bytes, with what was played
	start time.Time // when its first byte belongs
}

// Read implements io.Reader for the player.
func (q *queue) Read(p []byte) (int, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := copy(p, q.pcm)
	q.pcm = q.pcm[n:]
	clear(p[n:])
	q.end += len(p) - n
	return len(p), nil
}

// add puts a tone that starts now at its place. The pause before it stays right if
// the device plays late, for example while it starts.
func (q *queue) add(pcm []byte, now time.Time, bytesPerSecond int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	at := int(now.Sub(q.start).Seconds()*float64(bytesPerSecond)) &^ 1
	// A device that has played all tones reads silence all the time. If it is far
	// behind, it has stopped for a while: do not make up for that.
	stopped := len(q.pcm) == 0 && at-q.end > bytesPerSecond/5
	if q.start.IsZero() || at < q.end || stopped {
		at = q.end // the device has read this far already
		q.start = now.Add(-time.Duration(float64(at) / float64(bytesPerSecond) * float64(time.Second)))
	}
	q.pcm = append(q.pcm, make([]byte, at-q.end)...)
	q.pcm = append(q.pcm, pcm...)
	q.end = at + len(pcm)
}

// left returns the number of bytes that the player has not taken yet.
func (q *queue) left() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.pcm)
}

var (
	tones queue

	// player stays reachable: oto stops a player that the garbage collector
	// finalizes. It is nil if there is no audio device.
	player *oto.Player

	start sync.Once
)

// open opens the audio device.
func open(sampleRate int) {
	context, ready, err := oto.NewContext(&oto.NewContextOptions{
		SampleRate:   sampleRate,
		ChannelCount: 1, // mono
		Format:       oto.FormatSignedInt16LE,
	})
	if err != nil {
		return // the program is mute
	}
	<-ready
	player = context.NewPlayer(&tones)
	player.SetBufferSize(sampleRate / 10 * 2) // 100 ms: a device can ask for 70 ms at once
	player.Play()
	time.Sleep(100 * time.Millisecond) // a device can lose the first moment: let it be silent
}

// play adds the samples to the queue and returns at once. The caller waits until
// they have ended (see rt.SoundBackend).
func play(pcm []byte, sampleRate int) {
	start.Do(func() { open(sampleRate) })
	if player != nil {
		tones.add(pcm, time.Now(), sampleRate*2)
	}
}

// deviceLatency is more than the time that a sound takes from the player to the
// speaker.
const deviceLatency = 300 * time.Millisecond

// wait returns when the last tone has been heard. It gives up if the device stops.
func wait() {
	if player == nil {
		return
	}
	for left, tries := tones.left(), 0; left > 0 && tries < 100; tries++ {
		time.Sleep(10 * time.Millisecond)
		if n := tones.left(); n != left {
			left, tries = n, 0
		}
	}
	time.Sleep(deviceLatency)
}
