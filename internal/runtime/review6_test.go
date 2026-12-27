package runtime

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

// POINT and GET read the framebuffer while the text writer draws characters
// into it. Run with -race.
func TestReadPixelsWhilePrinting(t *testing.T) {
	sprite := make([]int16, 200)
	for name, read := range map[string]func(){
		"POINT": func() { Point(4, 4) },
		"GET":   func() { GraphicsGet(0, 0, 15, 15, &sprite) },
	} {
		t.Run(name, func(t *testing.T) {
			pretendWindow(t)
			ScreenMode(9)
			for i := 0; i < 300; i++ {
				fmt.Print("\033[HXY")
				read()
			}
		})
	}
}

// The window draws, in text and graphics modes, while the program changes the
// mode, prints and draws. Run with -race; a deadlock ends in the test timeout.
func TestWindowDrawsWhileProgramRuns(t *testing.T) {
	pretendWindow(t)
	window := &graphicsWindow{width: 640, height: 350}
	img := ebiten.NewImage(640, 400) // does not open a window
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
				window.Draw(img)
				window.Layout(1, 1)
				takeResize()
			}
		}
	}()
	defer wg.Wait()
	defer close(stop)
	for i := 0; i < 25; i++ {
		ScreenMode([]int{9, 0, 13, 0, 1}[i%5])
		SetColor(i%16, 1)
		Locate(3, 4)
		fmt.Print(strings.Repeat("x", 5000)) // more than one read of the pipe
		Pset(1, 1, 2)
		Cls(-1)
		Inkey()
		if i%7 == 0 {
			UninstallTextWriter()
		}
	}
}

// The generated samples have the length and the frequency of the tone, start
// and end silently, and leave the caller's timing to sleepFn.
func TestToneSamples(t *testing.T) {
	for _, tc := range []struct{ freq, seconds float64 }{{440, 1}, {1000, 0.375}, {37, 0.5}} {
		pcm := sineWavePCM(tc.freq, tc.seconds)
		if got, want := len(pcm)/2, int(tc.seconds*audioSampleRate); got != want {
			t.Errorf("%v Hz: %d samples, want %d", tc.freq, got, want)
		}
		var prev, peak int16
		rising := 0
		for i := 0; i < len(pcm); i += 2 {
			v := int16(uint16(pcm[i]) | uint16(pcm[i+1])<<8)
			if prev < 0 && v >= 0 {
				rising++
			}
			peak = max(peak, v)
			prev = v
		}
		if want := int(tc.freq * tc.seconds); rising < want-1 || rising > want {
			t.Errorf("%v Hz: %d periods in %v s, want about %d", tc.freq, rising, tc.seconds, want)
		}
		if peak < 25000 || prev > 500 || prev < -500 {
			t.Errorf("%v Hz: peak %d, last sample %d", tc.freq, peak, prev)
		}
	}
}

// The notes of one PLAY string: frequency, audible part and full time.
func TestPlayMixedStyles(t *testing.T) {
	origBackend, origSleep := SoundBackend, sleepFn
	defer func() { SoundBackend, sleepFn = origBackend, origSleep }()
	var got []string
	SoundBackend = func(freq, sec float64) { got = append(got, fmt.Sprintf("%.0fHz %.4f", freq, sec)) }
	sleepFn = func(d time.Duration) { got = append(got, fmt.Sprintf("wait %.4f", d.Seconds())) }
	playState = newMMLState()
	Play("T120 L4 ML O2 A MS A8 P8. MN >A2")
	want := "440Hz 0.5000, wait 0.5000, 440Hz 0.1875, wait 0.2500, wait 0.3750, 880Hz 0.8750, wait 1.0000"
	if s := strings.Join(got, ", "); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
}
