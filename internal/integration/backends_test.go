package integration

import (
	"path/filepath"
	"regexp"
	"testing"
)

// notCompared names the examples that TestBackendsAgree leaves out, with the reason.
var notCompared = map[string]string{
	"circle_draw": vmNoGraphics,
	"draw_shapes": vmNoGraphics,
	"line_draw":   vmNoGraphics,
	"paint_fill":  vmNoGraphics,
	"window_sine": vmNoGraphics,

	"play_music":  "plays for several seconds; the VM has no sound",
	"sound_tones": "plays for several seconds; the VM has no sound",

	"dynamic_array":  vmNoOnError,
	"error_handling": vmNoOnError,
	"random_file":    vmNoFields,

	"cylinder_volume": vmNoSingle,
	"sqrloop":         vmNoSingle,

	"exit_flow": "EXIT LOOP outside a loop: a compile error in the VM, and it prints RND",

	"date_time":      "prints the time",
	"timer_bench":    "prints a duration",
	"random_numbers": "RANDOMIZE TIMER",
	"memory_info":    "prints the free memory",

	"file_io":    "waits for a key with INKEY$",
	"gorilla":    "waits for a key with INKEY$",
	"inkey_loop": "waits for a key with INKEY$",
	"myfirst":    "endless loop",

	"seq_file_read": "reads a file that is not in the repository",
}

// exampleInput holds the stdin of the examples that read the keyboard.
var exampleInput = map[string]string{
	"if_block":    "85\n",
	"input_demo":  "Ann\n30\n1, 2.5, 3\n",
	"line_input":  "Ann, 1 Main Road\n",
	"on_gosub":    "2\n",
	"on_goto":     "3\n",
	"select_case": "60\n",
	"tempconv":    "50\n",
}

// screenCodes are the escape sequences of CLS, LOCATE and COLOR, which the VM
// does not write.
var screenCodes = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")

// TestBackendsAgree runs the examples as compiled programs and on the VM and
// compares the output.
func TestBackendsAgree(t *testing.T) {
	bin := buildExamples(t)
	if t.Failed() {
		return
	}
	for name := range notCompared {
		if _, ok := examples.src[name]; !ok {
			t.Errorf("notCompared: there is no example %q", name)
		}
	}
	slots := make(chan struct{}, 4) // programs that run at a time
	compared := 0
	for _, name := range examples.names {
		if reason, ok := notCompared[name]; ok {
			if reason == "" {
				t.Errorf("notCompared: %s has no reason", name)
			}
			t.Logf("%s is not compared: %s", name, reason)
			continue
		}
		compared++
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			stdin := exampleInput[name]
			want, stderr, code := execBasic(t, filepath.Join(bin, name), stdin)
			if code != 0 {
				t.Errorf("compiled: exit code %d, stderr: %.2000s", code, stderr)
			}
			got, err := vmExec(t, examples.src[name], stdin)
			got, want = norm(got), norm(screenCodes.ReplaceAllString(want, ""))
			if err != nil || got != want {
				t.Errorf("VM error: %v\nVM       %.2000q\ncompiled %.2000q", err, got, want)
			}
		})
	}
	if compared < 40 {
		t.Errorf("only %d examples are compared, want at least 40", compared)
	}
}
