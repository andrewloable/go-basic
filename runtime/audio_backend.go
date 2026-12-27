package runtime

import "math"

const (
	audioSampleRate = 44100
	audioBitDepth   = 2 // 16-bit signed PCM
)

// playPCM plays mono 16-bit signed samples and returns at once. It is nil if the
// program was built without the package runtime/sound.
var playPCM func(pcm []byte, sampleRate int)

// waitPCM waits until all samples of playPCM have been heard.
var waitPCM func()

// RegisterSound is called by the package runtime/sound when the program starts.
// The runtime does not import that package, because its audio library makes
// every program larger and needs cgo on Linux. The generated code of a program
// that uses sound does.
func RegisterSound(play func(pcm []byte, sampleRate int), wait func()) {
	playPCM, waitPCM = play, wait
}

// sineWavePCM generates 16-bit signed PCM samples for a sine wave tone.
func sineWavePCM(freqHz, durationSec float64) []byte {
	nSamples := int(float64(audioSampleRate) * durationSec)
	if nSamples < 1 {
		nSamples = 1
	}

	buf := make([]byte, nSamples*audioBitDepth)
	for i := 0; i < nSamples; i++ {
		t := float64(i) / float64(audioSampleRate)
		sample := math.Sin(2 * math.Pi * freqHz * t)

		// Apply a short fade-in/fade-out envelope to avoid clicks/pops.
		fadeSamples := audioSampleRate / 100 // ~10ms fade
		if fadeSamples > nSamples/2 {
			fadeSamples = nSamples / 2
		}
		if fadeSamples < 1 {
			fadeSamples = 1
		}
		if i < fadeSamples {
			sample *= float64(i) / float64(fadeSamples)
		} else if i > nSamples-fadeSamples {
			sample *= float64(nSamples-i) / float64(fadeSamples)
		}

		// Scale to 16-bit signed int range (-32768 to 32767).
		// Use 80% volume to avoid clipping.
		val := int16(sample * 0.8 * 32767)
		buf[i*2] = byte(val)
		buf[i*2+1] = byte(val >> 8)
	}
	return buf
}

// playTone starts a sine wave tone at the given frequency and duration and
// returns at once. The caller waits (see SoundBackend). Headless programs are
// mute, and so are programs without the package runtime/sound.
func playTone(freqHz, durationSec float64) {
	if GraphicsHeadless || playPCM == nil || freqHz <= 0 || durationSec <= 0 {
		return
	}
	// Clamp frequency to Nyquist limit.
	if freqHz > float64(audioSampleRate)/2 {
		freqHz = float64(audioSampleRate) / 2
	}

	playPCM(sineWavePCM(freqHz, durationSec), audioSampleRate)
	soundPlayed = true
}

// soundPlayed is true if a tone went to playPCM.
var soundPlayed bool

// WaitSound waits until the last tone has been heard. Without it, the end of the
// program would cut off what the audio device still has in its buffer.
func WaitSound() {
	if soundPlayed {
		waitPCM()
	}
}
