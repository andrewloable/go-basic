package runtime

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// SoundBackend is the function called by Sound and Play to produce a tone. It
// starts the tone and returns at once; the caller waits. Programs or tests can
// replace it.
var SoundBackend func(freqHz float64, durationSec float64) = playTone

// sleepFn is the sleep implementation. Overridden in tests to avoid blocking.
var sleepFn = time.Sleep

// Sound generates a tone at freqHz for a duration measured in 18.2-tick-per-
// second BASIC clock ticks. The tone comes from SoundBackend.
func Sound(freq, duration float64) {
	freq = math.RoundToEven(freq)
	if !((freq == 0 || freq >= 37) && freq <= 32767 && duration >= 0 && duration <= 65535) {
		Raise(5)
	}
	if duration == 0 {
		return
	}
	durationSec := duration / 18.2
	if freq > 0 { // 0 is a pause
		SoundBackend(freq, durationSec)
	}
	// The backend does not wait, so this sleep alone gives the timing.
	sleepFn(time.Duration(durationSec * float64(time.Second)))
}

// Beep implements BEEP: 800 Hz for a quarter of a second. Without a window the
// bell of the terminal does it. In headless mode it only takes its time.
func Beep() {
	if GraphicsHeadless || IsGraphicsWindowOpen() {
		Sound(800, 0.25*18.2)
		return
	}
	fmt.Print("\a")
}

// halfStepsAboveC maps each natural note to the number of half-steps above C.
var halfStepsAboveC = map[byte]int{
	'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11,
}

// mmlFreq returns the frequency of note number n of the PLAY command N. Note 1 is
// the C of octave 0, and note 34, the A of octave 2, has 440 Hz.
func mmlFreq(n int) float64 { return 440.0 * math.Pow(2, float64(n-34)/12.0) }

// mmlNoteFreq computes the frequency for note (A-G) with sharps/flats at octave.
func mmlNoteFreq(note byte, sharps int, octave int) float64 {
	return mmlFreq(octave*12 + halfStepsAboveC[note] + sharps + 1)
}

// mmlState holds the current state of the MML interpreter.
type mmlState struct {
	octave     int     // current octave (0-6, default 4); octave 3 starts with middle C
	length     int     // default note length (1-64, default 4 = quarter)
	tempo      int     // quarter notes per minute (32-255, default 120)
	musicStyle float64 // note duration fraction (MN=7/8, ML=1, MS=3/4)
}

// playState is kept from one PLAY statement to the next.
var playState = newMMLState()

// newMMLState returns a default MML state.
func newMMLState() mmlState {
	return mmlState{octave: 4, length: 4, tempo: 120, musicStyle: 7.0 / 8.0}
}

// noteDurationSec computes the full time of a note or rest in seconds from
// length (1,2,4,8,16,32,64) and the number of dots after it. Each dot makes the
// note longer by a half: 3/2, 9/4, ... The music style is not
// included: it only shortens the audible part of a note.
func (s mmlState) noteDurationSec(length int, dots int) float64 {
	// One beat = 60/tempo seconds. length=4 means quarter note = 1 beat.
	beatSec := 60.0 / float64(s.tempo)
	dur := beatSec * 4.0 / float64(length)
	return dur * math.Pow(1.5, float64(dots))
}

// playNote plays a note, or a rest if freq is 0, that takes full seconds. MN and
// MS shorten the tone; the rest of the note's time is silent.
func (s mmlState) playNote(freq, full float64) {
	if freq > 0 {
		SoundBackend(freq, full*s.musicStyle)
	}
	sleepFn(time.Duration(full * float64(time.Second)))
}

// Play interprets a BASIC MML (Music Macro Language) command string and
// generates tones via Sound(). Commands are case-insensitive. Octave, length,
// tempo and style stay as they are for the next PLAY statement.
//
// Supported commands:
//
//	A-G           Play note (optional: # or + for sharp, - for flat,
//	              digit(s) for note length, dots for a dotted note)
//	N n           Play note n (1-84, from C of octave 0 up); N0 is a rest
//	O n           Set octave (0-6)
//	>             Increase octave by 1
//	<             Decrease octave by 1
//	L n           Set default note length (1-64)
//	T n           Set tempo in BPM (32-255)
//	P n           Pause/rest for length n
//	MN            Music normal (7/8 of beat)
//	ML            Music legato (full beat)
//	MS            Music staccato (3/4 of beat)
//	MF            Music foreground (ignored — always synchronous)
//	MB            Music background (ignored — always synchronous)
func Play(cmd string) {
	s := &playState
	upper := strings.NewReplacer(" ", "", "\t", "", "\n", "", ";", "").Replace(strings.ToUpper(cmd))
	i := 0
	n := len(upper)

	readInt := func() (int, bool) {
		j := i
		for j < n && unicode.IsDigit(rune(upper[j])) {
			j++
		}
		if j == i {
			return 0, false
		}
		v, err := strconv.Atoi(upper[i:j])
		if err != nil {
			return 0, false
		}
		i = j
		return v, true
	}

	// number reads the value of a command: a missing one or one out of range is error 5.
	number := func(low, high int) int {
		v, ok := readInt()
		if !ok || v < low || v > high {
			Raise(5)
		}
		return v
	}

	// noteLength reads the length after a note. Without one, or with 0, L counts.
	noteLength := func() int {
		if i < n && unicode.IsDigit(rune(upper[i])) {
			if v := number(0, 64); v > 0 {
				return v
			}
		}
		return s.length
	}

	readDots := func() (dots int) {
		for ; i < n && upper[i] == '.'; i++ {
			dots++
		}
		return dots
	}

	for i < n {
		ch := upper[i]
		switch {
		case ch == 'O':
			i++
			s.octave = number(0, 6)

		case ch == '>':
			i++
			if s.octave < 6 {
				s.octave++
			}

		case ch == '<':
			i++
			if s.octave > 0 {
				s.octave--
			}

		case ch == 'L':
			i++
			s.length = number(1, 64)

		case ch == 'T':
			i++
			s.tempo = number(32, 255)

		case ch == 'M':
			i++
			switch {
			case i < n && upper[i] == 'N':
				s.musicStyle = 7.0 / 8.0
			case i < n && upper[i] == 'L':
				s.musicStyle = 1.0
			case i < n && upper[i] == 'S':
				s.musicStyle = 3.0 / 4.0
			case i < n && (upper[i] == 'F' || upper[i] == 'B'):
				// ignore foreground/background — always synchronous
			default:
				Raise(5)
			}
			i++

		case ch == 'P':
			// Pause/rest.
			i++
			length := number(0, 64)
			dots := readDots()
			switch {
			case length > 0:
				s.playNote(0, s.noteDurationSec(length, dots))
			case dots > 0:
				Raise(5)
			}

		case ch == 'N':
			i++
			freq := 0.0 // N0 is a rest
			if v := number(0, 84); v > 0 {
				freq = mmlFreq(v)
			}
			s.playNote(freq, s.noteDurationSec(s.length, readDots()))

		case ch >= 'A' && ch <= 'G':
			note := ch
			i++
			// Accidentals.
			sharps := 0
			if i < n && (upper[i] == '#' || upper[i] == '+') {
				sharps = 1
				i++
			} else if i < n && upper[i] == '-' {
				sharps = -1
				i++
			}
			// There must be a black key: no E#, B#, C- or F-.
			if sharps > 0 && (note == 'E' || note == 'B') || sharps < 0 && (note == 'C' || note == 'F') {
				Raise(5)
			}
			length := noteLength()
			s.playNote(mmlNoteFreq(note, sharps, s.octave), s.noteDurationSec(length, readDots()))

		default:
			Raise(5) // also X and =, which need the address of a variable
		}
	}
}
