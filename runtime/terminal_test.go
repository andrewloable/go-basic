//go:build linux || darwin

package runtime

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// After Ctrl-Z and bg the shell sets its own mode, and fg of a running program sends no
// signal. The next statement that reads keys must make the terminal raw again.
func TestRawModeAfterBackground(t *testing.T) {
	withTerminal(t, func(*os.File) {
		if !initRawTerminal() {
			t.Error("no raw mode")
			return
		}
		mode := func(req uintptr, m *syscall.Termios) {
			if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, os.Stdin.Fd(), req, uintptr(unsafe.Pointer(m))); errno != 0 {
				t.Error(errno)
			}
		}
		termMu.Lock()
		mode(ioctlSetTermios, termState)
		termStale = true
		termMu.Unlock()
		initRawTerminal()
		var m syscall.Termios
		mode(ioctlGetTermios, &m)
		if m.Lflag&(syscall.ICANON|syscall.ECHO) != 0 {
			t.Error("the terminal still reads lines")
		}
	})
}

// kill must end a program whose output waits, for example after Ctrl-S.
func TestKillWithBlockedOutput(t *testing.T) {
	if os.Getenv("GOBASIC_BLOCKED_OUTPUT") != "" {
		RunMain(func() {
			for {
				Out.Item("hello world")
				Out.Newline()
			}
		})
	}
	keyboard, tty, err := openPty()
	if err != nil {
		t.Skip("no pseudo-terminal: ", err)
	}
	defer keyboard.Close()
	defer tty.Close()
	cmd := exec.Command(os.Args[0], "-test.run=^TestKillWithBlockedOutput$")
	cmd.Env = append(os.Environ(), "GOBASIC_BLOCKED_OUTPUT=1")
	cmd.Stdout = tty
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := keyboard.Read(make([]byte, 1)); err != nil { // the output has started
		t.Error(err)
	}
	time.Sleep(300 * time.Millisecond) // nobody reads: the buffer of the terminal gets full
	_ = cmd.Process.Signal(syscall.SIGTERM)
	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Error("the program still runs")
		_ = cmd.Process.Kill()
		<-ended
	}
}
