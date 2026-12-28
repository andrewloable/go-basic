package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// modulePath is the module of the runtime package, as go.mod declares it.
const modulePath = "github.com/andrewloable/go-basic"

// compile translates a BASIC file and builds it into the executable outputBin.
func compile(inputFile, outputBin string) error {
	return compileFile(inputFile, outputBin, nil)
}

// compileFile is compile with an optional warnings writer, see transpileFile.
func compileFile(inputFile, outputBin string, warnings io.Writer) error {
	if err := checkOutput(inputFile, outputBin); err != nil {
		return err
	}
	goSrc, err := transpileFile(inputFile, warnings)
	if err != nil {
		return err
	}
	return buildProgram(goSrc, outputBin)
}

// buildProgram builds the Go source of a program into the executable outputBin.
// The build runs in a temporary copy of this module that holds only the runtime
// package and the program (package app), so it does not depend on the current
// directory.
func buildProgram(goSrc, outputBin string) error {
	absOut, err := filepath.Abs(outputBin)
	if err != nil {
		return err
	}
	if info, err := os.Stat(absOut); err == nil && info.IsDir() {
		return fmt.Errorf("output %s is a directory", outputBin)
	}
	if _, err := exec.LookPath("go"); err != nil {
		return errors.New("compile needs the Go toolchain: https://go.dev/dl/")
	}

	// Do not die from Ctrl-C or kill here, but stop the go command, so that the
	// temporary directory is removed.
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) { // nohup
		signals = append(signals, syscall.SIGHUP)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()

	dir, err := os.MkdirTemp(os.Getenv("GOTMPDIR"), "go-basic-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if dir, err = filepath.Abs(dir); err != nil { // GOTMPDIR can be relative
		return err
	}

	if err := writeModule(dir); err != nil {
		return err
	}
	appDir := filepath.Join(dir, "app")
	if err := os.Mkdir(appDir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(appDir, "main.go"), []byte(goSrc), 0o644); err != nil {
		return err
	}

	// -mod=readonly and GOWORK=off: settings of the user for other modules must
	// not apply here, and GO111MODULE=off would ignore go.mod. -trimpath: without it the build cache could not reuse the
	// runtime package, because the directory has a new name each time.
	cmd := exec.CommandContext(ctx, "go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", absOut, "./app")
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GO111MODULE=on", "GOTMPDIR="+dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("go build failed: %w\n%s", err, programErrors(string(out)))
	}
	return nil
}

// writeModule writes the embedded module files to dir, without the tests.
func writeModule(dir string) error {
	return fs.WalkDir(runtimeFS, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if strings.HasSuffix(name, "_test.go") {
			return nil
		}
		data, err := runtimeFS.ReadFile(name)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

// compilerError finds an error message in the output of a C compiler.
var compilerError = regexp.MustCompile(`(?i)\berror:`)

// programErrors removes the C compiler warnings of dependencies from the output
// of go build. The output has one block for each package, which starts with a
// "# package" line. A block of a dependency goes only if it has warnings and no
// error, so that a missing system library is still reported.
func programErrors(output string) string {
	var kept, block bytes.Buffer
	flush := func() {
		text := block.String()
		block.Reset()
		dependency := strings.HasPrefix(text, "# ") && !strings.HasPrefix(text, "# "+modulePath)
		if dependency && strings.Contains(text, "warning:") && !compilerError.MatchString(text) {
			return
		}
		kept.WriteString(text)
	}
	for _, line := range strings.SplitAfter(output, "\n") {
		if strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "go: ") {
			flush()
		}
		block.WriteString(line)
	}
	flush()
	if strings.TrimSpace(kept.String()) == "" {
		return strings.TrimSpace(output)
	}
	return strings.TrimSpace(kept.String())
}
