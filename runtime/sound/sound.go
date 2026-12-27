// Package sound plays the tones of SOUND, PLAY and BEEP. It is the only package
// that uses Oto.
//
// The generated code of a program that uses sound imports it for its side
// effect: it registers the player with the runtime.
package sound

import (
	"bytes"
	"sync"

	"github.com/ebitengine/oto/v3"

	rt "github.com/loabletech/go-basic/runtime"
)

func init() { rt.RegisterSound(play) }

var (
	audioCtx     *oto.Context
	audioOnce    sync.Once
	audioInitErr error

	// lastPlayer keeps the current player reachable: oto stops a player that
	// the garbage collector finalizes, even while it still sounds.
	lastPlayer *oto.Player
)

// initAudio lazily initializes the oto audio context on first use.
func initAudio(sampleRate int) error {
	audioOnce.Do(func() {
		op := &oto.NewContextOptions{
			SampleRate:   sampleRate,
			ChannelCount: 1, // mono
			Format:       oto.FormatSignedInt16LE,
		}
		var readyCh chan struct{}
		audioCtx, readyCh, audioInitErr = oto.NewContext(op)
		if audioInitErr == nil {
			<-readyCh // wait for the context to be ready
		}
	})
	return audioInitErr
}

// play starts the samples and returns at once. It stops the ones before.
func play(pcm []byte, sampleRate int) {
	if err := initAudio(sampleRate); err != nil {
		return // silently fail if audio not available
	}
	if lastPlayer != nil {
		lastPlayer.Close()
	}
	lastPlayer = audioCtx.NewPlayer(bytes.NewReader(pcm))
	lastPlayer.Play()
}
