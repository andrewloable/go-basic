package integration

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const recordRate = 44100

// record runs a program with a virtual sound card and returns what the card played.
func record(t *testing.T, src string) []float64 {
	t.Helper()
	needTools(t, "pulseaudio", "pactl", "parec")
	bin := buildBasic(t, src)
	dir := t.TempDir()
	asound := filepath.Join(dir, "asound.conf")
	conf := "pcm.!default { type pulse }\nctl.!default { type pulse }\n"
	if err := os.WriteFile(asound, []byte("</usr/share/alsa/alsa.conf>\n"+conf), 0o644); err != nil {
		t.Fatal(err)
	}
	env := append(os.Environ(), "PULSE_SERVER=unix:"+dir+"/socket", "XDG_RUNTIME_DIR="+dir, "HOME="+dir,
		"ALSA_CONFIG_PATH="+asound, "GOBASIC_HEADLESS=0")
	start := func(name string, args ...string) *exec.Cmd {
		cmd := exec.Command(name, args...)
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		return cmd
	}
	start("pulseaudio", "-n", "--daemonize=no", "--high-priority=no", "--realtime=no", "--exit-idle-time=-1", "--use-pid-file=no",
		"-L", "module-null-sink sink_name=test", "-L", "module-native-protocol-unix auth-anonymous=1 socket="+dir+"/socket")
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		cmd := exec.Command("pactl", "info")
		cmd.Env = env
		out, err := cmd.CombinedOutput()
		if err == nil {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("pulseaudio does not start: %s", out)
		}
	}
	var pcm bytes.Buffer
	rec := exec.Command("parec", "--device=test.monitor", "--format=s16le", "--channels=1", "--rate=44100", "--latency-msec=20")
	rec.Env, rec.Stdout = env, &pcm
	if err := rec.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	cmd := exec.Command(bin)
	cmd.Env = env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	time.Sleep(500 * time.Millisecond)
	_ = rec.Process.Signal(os.Interrupt)
	_ = rec.Wait()
	samples := make([]float64, pcm.Len()/2)
	for i := range samples {
		samples[i] = float64(int16(binary.LittleEndian.Uint16(pcm.Bytes()[2*i:]))) / 32768
	}
	return samples
}

// listen records a program and checks the sound. On a busy computer the sound card can
// run out of data, so a recording with errors is repeated: a fault of the program is in
// all three.
func listen(t *testing.T, src string, check func(samples []float64, fail func(format string, args ...any))) {
	t.Helper()
	for try := 1; ; try++ {
		report, failed := t.Logf, false
		if try == 3 {
			report = t.Errorf
		}
		check(record(t, src), func(format string, args ...any) {
			failed = true
			report(format, args...)
		})
		if !failed || try == 3 {
			return
		}
	}
}

// tone is a part of a recording that is not silent.
type tone struct{ start, length, freq float64 } // seconds and Hz

// tones finds the tones between the pauses.
func tones(samples []float64) []tone {
	const window = recordRate / 200 // 5 ms
	var found []tone
	begin := -1
	for i := 0; i+window <= len(samples)+window; i += window {
		loud := false
		for _, s := range samples[min(i, len(samples)):min(i+window, len(samples))] {
			loud = loud || math.Abs(s) > 0.02
		}
		switch {
		case loud && begin < 0:
			begin = i
		case !loud && begin >= 0:
			found = append(found, tone{float64(begin) / recordRate, float64(i-begin) / recordRate, pitch(samples[begin:i])})
			begin = -1
		}
	}
	return found
}

// pitch returns the frequency of a tone: it counts the waves of its middle half.
func pitch(s []float64) float64 {
	s = s[len(s)/4 : len(s)*3/4]
	first, last, waves := 0.0, 0.0, 0
	for i := 1; i < len(s); i++ {
		if s[i-1] < 0 && s[i] >= 0 {
			at := float64(i-1) + s[i-1]/(s[i-1]-s[i])
			if waves == 0 {
				first = at
			}
			last = at
			waves++
		}
	}
	if waves < 2 {
		return 0
	}
	return float64(waves-1) / (last - first) * recordRate
}

// checkTones compares the frequencies within 1 % and the times within 40 ms. Each
// note starts gap seconds after the one before.
func checkTones(fail func(string, ...any), got []tone, freqs, starts, lengths []float64) {
	if len(got) != len(freqs) {
		fail("%d tones, want %d: %.3v", len(got), len(freqs), got)
		return
	}
	for i, g := range got {
		if math.Abs(g.freq/freqs[i]-1) > 0.01 {
			fail("tone %d: %.1f Hz, want %.1f", i, g.freq, freqs[i])
		}
		if start := g.start - got[0].start; math.Abs(start-starts[i]) > 0.04 {
			fail("tone %d starts at %.3f s, want %.3f", i, start, starts[i])
		}
		if math.Abs(g.length-lengths[i]) > 0.04 {
			fail("tone %d takes %.3f s, want %.3f", i, g.length, lengths[i])
		}
	}
}

// PLAY has the right notes and tempo, and the last note is complete.
func TestSoundPlay(t *testing.T) {
	c := 440 * math.Pow(2, 3.0/12) // the C above the A of octave 2
	half := func(n float64) float64 { return c * math.Pow(2, n/12) }
	listen(t, "PLAY \"O2 L4 A\"\nPLAY \"O3 L8 C D E MS G ML L4 A\"\n", func(samples []float64, fail func(string, ...any)) {
		checkTones(fail, tones(samples),
			[]float64{440, c, half(2), half(4), half(7), 880},
			[]float64{0, 0.5, 0.75, 1, 1.25, 1.5},
			[]float64{0.4375, 0.21875, 0.21875, 0.21875, 0.1875, 0.5})
	})
}

// SOUND and BEEP: 18.2 ticks are one second.
func TestSoundSound(t *testing.T) {
	listen(t, "SOUND 440, 9.1\nDELAY .2\nSOUND 1000, 4.55\nDELAY .2\nSOUND 2000, 1.82\nEND\n", func(samples []float64, fail func(string, ...any)) {
		checkTones(fail, tones(samples), []float64{440, 1000, 2000}, []float64{0, 0.7, 1.15}, []float64{0.5, 0.25, 0.1})
	})
}

// The example has 27 notes. No click: the sound never jumps faster
// than its tones move.
func TestSoundExample(t *testing.T) {
	listen(t, example(t, "play_music.bas"), func(samples []float64, fail func(string, ...any)) {
		got := tones(samples)
		if len(got) != 8+4+15 {
			fail("%d notes, want 27", len(got))
		}
		peak, jump, at := 0.0, 0.0, 0
		for i := 1; i < len(samples); i++ {
			peak = max(peak, math.Abs(samples[i]))
			if d := math.Abs(samples[i] - samples[i-1]); d > jump {
				jump, at = d, i
			}
		}
		t.Logf("peak %.3f, largest step %.3f at %.3f s", peak, jump, float64(at)/recordRate)
		if len(got) > 0 {
			if last := got[len(got)-1].length; math.Abs(last-1*0.875) > 0.04 {
				fail("the last note takes %.3f s, want 0.875", last)
			}
		}
		// A sine of the highest note, 1047 Hz or less, moves at most this far.
		if limit := peak * 2 * math.Pi * 2100 / recordRate * 1.3; jump > limit {
			fail("a click: the sound jumps by %.3f, want at most %.3f", jump, limit)
		}
	})
}
