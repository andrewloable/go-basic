package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// deviceModules are in every program with a window or sound.
var deviceModules = []string{"github.com/hajimehoshi/ebiten", "github.com/ebitengine/oto"}

// wantModules checks which of deviceModules are linked into bin.
func wantModules(t *testing.T, bin string, window, sound bool) {
	t.Helper()
	out, err := exec.Command("go", "version", "-m", bin).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for i, want := range []bool{window, sound} {
		if got := strings.Contains(string(out), deviceModules[i]); got != want {
			t.Errorf("%s: contains %s = %t, want %t", filepath.Base(bin), deviceModules[i], got, want)
		}
	}
}

func TestCompiledProgramLinksOnlyWhatItUses(t *testing.T) {
	for _, tc := range []struct {
		name, src     string
		window, sound bool
	}{
		{"text", "PRINT \"hi\"\n", false, false},
		{"graphics", "SCREEN 9\nPSET (1,1), 3\nPRINT \"hi\"\n", true, false},
		{"sound", "SOUND 440, .1\nPRINT \"hi\"\n", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "p.exe")
			checkCompile(t, compile(writeBas(t, "p.bas", tc.src), bin))
			wantOutput(t, bin, "hi")
			wantModules(t, bin, tc.window, tc.sound)
		})
	}
}

// A text program needs no cgo and no modules besides this one: it is built with
// an empty module cache and without network.
func TestTextProgramNeedsNoCgoAndNoModules(t *testing.T) {
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("GOOS", "linux")
	t.Setenv("GOMODCACHE", t.TempDir())
	t.Setenv("GOPROXY", "off")
	bin := filepath.Join(t.TempDir(), "h")
	if err := compile(writeBas(t, "h.bas", "PRINT \"hi\"\n"), bin); err != nil {
		t.Fatal(err)
	}
	wantModules(t, bin, false, false)
}

// The tool and the VM must start without a display.
func TestToolHasNoWindow(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".", "./internal/vm").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range deviceModules {
		if strings.Contains(string(out), m) {
			t.Errorf("the tool or the VM imports %s", m)
		}
	}
}

// Without a display a graphics program ends with a message, not with the panic
// of Ebitengine. A text program runs.
func TestProgramsWithoutDisplay(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux programs use the variable DISPLAY")
	}
	run := func(src string) (string, error) {
		bin := filepath.Join(t.TempDir(), "p")
		checkCompile(t, compile(writeBas(t, "p.bas", src), bin))
		cmd := exec.Command(bin)
		for _, v := range os.Environ() {
			if !strings.HasPrefix(v, "DISPLAY=") && !strings.HasPrefix(v, "GOBASIC_HEADLESS=") {
				cmd.Env = append(cmd.Env, v)
			}
		}
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	if out, err := run("PRINT \"hi\"\n"); err != nil || out != "hi" {
		t.Errorf("text program: %q, error %v", out, err)
	}
	out, err := run("SCREEN 9\n")
	if err == nil || !strings.Contains(out, "needs a display") || strings.Contains(out, "panic") {
		t.Errorf("graphics program: %q, error %v, want a message about the display", out, err)
	}
}

// A program with graphics and sound runs with the real devices of this computer. A
// window appears for a moment.
func TestProgramWithDevices(t *testing.T) {
	if os.Getenv("GOBASIC_DEVICE_TESTS") != "1" {
		t.Skip("GOBASIC_DEVICE_TESTS is not 1")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "p.exe")
	checkCompile(t, compile(writeBas(t, "p.bas", "SCREEN 9\nLINE (10,10)-(50,50), 4, BF\nPRINT \"hi\"\nSOUND 440, 4\nSCREEN 0\nPRINT \"text\"\nSCREEN 13\nPSET (1,1), 7\nDELAY .5\n"+
		"OPEN \"out\" FOR OUTPUT AS #1\nPRINT #1, POINT(1,1); INKEY$\nCLOSE\nSYSTEM\n"), bin))
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = dir
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GOBASIC_HEADLESS=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(dir, "out"))
	if got := strings.TrimSpace(string(data)); err != nil || got != "7" {
		t.Errorf("got %q (%v), want 7", got, err)
	}
}

// Sound plays at its right speed: the program lasts as long as its tone, which is too
// high to hear.
func TestSoundSpeed(t *testing.T) {
	if os.Getenv("GOBASIC_DEVICE_TESTS") != "1" {
		t.Skip("GOBASIC_DEVICE_TESTS is not 1")
	}
	bin := filepath.Join(t.TempDir(), "p.exe")
	checkCompile(t, compile(writeBas(t, "p.bas", "SOUND 22050, 54.6\nPRINT \"hi\"\n"), bin))
	cmd := exec.Command(bin)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GOBASIC_HEADLESS=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	start := time.Now()
	out, err := cmd.CombinedOutput()
	if d := time.Since(start); err != nil || d < 2900*time.Millisecond || d > 6*time.Second {
		t.Errorf("a tone of 3 seconds takes %v (%v)\n%s", d, err, out)
	}
}
