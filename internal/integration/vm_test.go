package integration

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// vmSourceEnv holds the BASIC source for a copy of the test binary that only runs
// this program on the VM. In a process of its own a program has its own working
// directory and runtime state, and it can be stopped when it does not end. The
// source is in base64, because Windows replaces bytes that are not valid UTF-8 in
// environment variables.
const vmSourceEnv = "GOBASIC_TEST_VM_SOURCE"

// What the VM cannot do, for behaviourCase.vmSkip and the lists of examples.
const (
	vmNoOnError  = "ON ERROR, ERROR and RESUME are not supported by the VM (reports a compile error)"
	vmNoFields   = "FIELD, LSET, RSET, GET and PUT are not supported by the VM (reports a compile error)"
	vmNoGraphics = "graphics statements are not supported by the VM (reports a compile error)"
	vmNoSingle   = "the VM calculates SINGLE values as DOUBLE and prints up to 16 digits"
	vmNoScreen   = "CLS, LOCATE and COLOR have no effect in the VM: it writes no escape sequences and does not move the cursor"
)

func TestMain(m *testing.M) {
	if src, ok := os.LookupEnv(vmSourceEnv); ok {
		os.Unsetenv(vmSourceEnv)
		text, err := base64.StdEncoding.DecodeString(src)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(vmMain(string(text)))
	}
	code := m.Run()
	removeExamples()
	os.Exit(code)
}

// vmMain runs src on the VM with the stdin and stdout of this process.
func vmMain(src string) int {
	stdin, err := io.ReadAll(os.Stdin)
	if err == nil {
		var out string
		out, err = vmRun(src, string(stdin))
		fmt.Print(out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// vmExec runs src on the VM in an empty directory and returns its output. A
// program that needs more than 10 seconds is an error.
func vmExec(t *testing.T, src, stdin string) (string, error) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS=1", vmSourceEnv+"="+base64.StdEncoding.EncodeToString([]byte(src)))
	cmd.Stdin = strings.NewReader(stdin)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	if ctx.Err() != nil {
		return out.String(), errors.New("program did not end in time")
	}
	if err != nil {
		return out.String(), fmt.Errorf("%w: %.2000s", err, strings.TrimSpace(errOut.String()))
	}
	return out.String(), nil
}

// checkVM runs a row of a behaviour table on the VM. A row with vmSkip runs too,
// so that the log shows when its reason is out of date.
func checkVM(t *testing.T, tc behaviourCase) {
	t.Helper()
	got, err := vmExec(t, tc.src, tc.stdin)
	want := tc.want
	if !tc.exact {
		got, want = norm(got), norm(want)
	}
	ok := err == nil && got == want
	switch {
	case tc.vmSkip != "" && ok:
		t.Logf("the VM passes now, remove vmSkip: %s", tc.vmSkip)
	case tc.vmSkip != "":
		t.Logf("not compared with the VM: %s", tc.vmSkip)
	case !ok:
		t.Errorf("VM:\ngot  %q, error %v\nwant %q", got, err, want)
	}
}

// skipVM sets vmSkip in all rows of a table.
func skipVM(reason string, cases []behaviourCase) []behaviourCase {
	for i := range cases {
		cases[i].vmSkip = reason
	}
	return cases
}
