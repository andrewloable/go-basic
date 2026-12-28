package integration

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// moduleRoot returns the directory that holds go.mod. Generated programs must
// be built below it, because they import an internal package.
func moduleRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// buildBasic transpiles src, builds it and returns the path of the binary.
func buildBasic(t *testing.T, src string) string {
	t.Helper()
	goSrc, parseErrs, semErrs, err := transpile(src)
	if err != nil || len(parseErrs) > 0 || len(semErrs) > 0 {
		t.Fatalf("transpile: err=%v parse errors=%v semantic errors=%v", err, parseErrs, semErrs)
	}
	dir, err := os.MkdirTemp(moduleRoot(t), "_behaviour_*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(goSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "prog.exe")
	// Without symbol tables the linker, which takes most of the time, is faster.
	build := exec.Command("go", "build", "-ldflags=-s -w", "-o", bin, ".")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s\n--- generated source ---\n%s", err, out, goSrc)
	}
	return bin
}

// execBasic runs a binary made by buildBasic without a window, in an empty
// directory, and returns its output and exit code. A program that needs more
// than 10 seconds fails the test.
func execBasic(t *testing.T, bin, stdin string) (stdout, stderr string, exitCode int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS=1")
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("program did not end in time\nstdout: %.500s", out.String())
	}
	if err != nil && cmd.ProcessState == nil {
		t.Fatalf("cannot start program: %v", err)
	}
	return out.String(), errOut.String(), cmd.ProcessState.ExitCode()
}

// runBasic builds and runs src and returns its stdout. The program must end
// with exit code 0.
func runBasic(t *testing.T, src, stdin string) string {
	t.Helper()
	stdout, stderr, code := execBasic(t, buildBasic(t, src), stdin)
	if code != 0 {
		t.Fatalf("exit code %d\nstdout: %.500s\nstderr: %.2000s", code, stdout, stderr)
	}
	return stdout
}

// norm collapses each run of whitespace to one space.
func norm(s string) string { return strings.Join(strings.Fields(s), " ") }

type behaviourCase struct {
	name, src, stdin, want string
	exact                  bool   // compare every byte instead of norm()
	vmSkip                 string // why the VM does not give this output; "" = it must
}

func runBehaviour(t *testing.T, cases []behaviourCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, want := runBasic(t, tc.src, tc.stdin), tc.want
			if !tc.exact {
				got, want = norm(got), norm(want)
			}
			if got != want {
				t.Errorf("got  %q\nwant %q", got, want)
			}
			checkVM(t, tc)
		})
	}
}

func TestBehaviour(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "hello", src: "PRINT \"hi\"\n", want: "hi"},
		{name: "for_loop", src: "FOR I = 1 TO 3\nPRINT I\nNEXT I\n", want: "1 2 3"},
		{name: "string_funcs", src: "PRINT LEFT$(\"hello\", 2)\n", want: "he"},
		{name: "stdin", src: "INPUT A\nPRINT A + 1\n", stdin: "4\n", want: "? 5"},
	})
}

// Ctrl-\ ends a program that has not used the keyboard yet, without the stacks of Go.
func TestQuitSignal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGQUIT")
	}
	cmd := exec.Command(buildBasic(t, "PRINT \"run\"\nDO: X = X + 1: LOOP\n"))
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Kill()
	if _, err := out.Read(make([]byte, 8)); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Process.Signal(syscall.SIGQUIT)
	_ = cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 130 || stderr.Len() > 0 {
		t.Errorf("exit code %d, want 130; stderr: %.200s", code, stderr.String())
	}

	// Ctrl-C and kill must look like a signal to the shell: a script stops only then.
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		if signal.Ignored(sig) { // go test & in a script: the program ignores it too
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, cmd.Path)
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if _, err := out.Read(make([]byte, 8)); err != nil {
			t.Error(err)
		}
		_ = cmd.Process.Signal(sig)
		_ = cmd.Wait()
		if got, want := cmd.ProcessState.String(), "signal: "+sig.String(); got != want {
			t.Errorf("ended with %q, want %q", got, want)
		}
	}
}
