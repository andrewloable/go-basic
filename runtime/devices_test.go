package runtime

import (
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"testing"
)

// Without the package runtime/window, SCREEN and the drawing statements work on
// the framebuffer, and the text still goes to the standard output.
func TestProgramWithoutWindow(t *testing.T) {
	const env = "GOBASIC_TEST_NO_WINDOW"
	if os.Getenv(env) == "1" {
		GraphicsHeadless = false
		RunMain(func() {
			ScreenMode(9)
			Pset(1, 1, 3)
			Out.Item(Point(1, 1))
			ScreenMode(0)
			playTone(440, 0.01)
			if IsGraphicsWindowOpen() || IsTextWriterActive() {
				os.Exit(3)
			}
		})
		os.Exit(0)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestProgramWithoutWindow$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), env+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "3" {
		t.Errorf("output %q, error %v, want 3", out, err)
	}
}

// Only Windows has cmd.exe, but other systems can have the variable COMSPEC.
func TestShellUsesSystemShell(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("COMSPEC is right on Windows")
	}
	t.Setenv("COMSPEC", "/no/such/cmd.exe")
	if err := Shell("test -n \"$HOME$PATH\""); err != nil {
		t.Errorf("Shell: %v", err)
	}
}
