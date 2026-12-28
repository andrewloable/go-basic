package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/andrewloable/go-basic/internal/codegen"
	"github.com/andrewloable/go-basic/internal/lexer"
	"github.com/andrewloable/go-basic/internal/parser"
	"github.com/andrewloable/go-basic/internal/semantic"
)

// version is the release this source belongs to: the same as the git tag.
const version = "v1.1.0"

const shortUsage = `go-basic — Turbo BASIC / QBasic to Go Transpiler

Usage:
  go-basic transpile <file.bas>                Transpile to Go source (stdout)
  go-basic transpile <file.bas> -o <file.go>   Transpile and write to a file
  go-basic compile <file.bas>                  Compile to executable binary
  go-basic compile <file.bas> -o <output>      Compile with custom output name
  go-basic help                                Show detailed help
  go-basic version                             Show the version

Options:
  --force   Print parse and semantic errors as warnings and continue.
            The generated program can be incomplete.

Description:
  Reads a Turbo BASIC or QBasic source file (.bas), parses it, performs
  semantic analysis, and generates equivalent Go source code.

  compile needs the Go toolchain (https://go.dev/dl/). The first compile of a
  program with graphics or sound also needs network access to download the
  modules for them.

  The generated Go code depends on the runtime library at:
    github.com/andrewloable/go-basic/runtime
`

const detailedHelp = `Supported BASIC Features:
  Statements   PRINT, INPUT, LET, IF/THEN/ELSE, FOR/NEXT, WHILE/WEND,
               DO/LOOP, SELECT CASE, GOTO, GOSUB/RETURN, DEF FN,
               SUB, FUNCTION, DIM, REDIM, CONST, TYPE, SWAP, END, STOP
  I/O          OPEN, CLOSE, PRINT#, INPUT#, LINE INPUT, WRITE#,
               GET, PUT, FIELD, LSET, RSET, LOC, LOF, EOF, SEEK
  Graphics     SCREEN, PSET, PRESET, LINE, CIRCLE, PAINT, DRAW,
               GET, PUT, PALETTE, COLOR, VIEW, WINDOW, CLS
  Audio        SOUND, PLAY
  Data         DATA, READ, RESTORE
  Types        INTEGER (%), LONG (&), SINGLE (!), DOUBLE (#), STRING ($)
  Operators    +, -, *, /, \, MOD, ^, AND, OR, XOR, NOT, EQV, IMP

Screen Modes:
  SCREEN 0     Text mode (80x25)
  SCREEN 1     CGA 320x200, 4 colors
  SCREEN 2     CGA 640x200, 2 colors
  SCREEN 7     EGA 320x200, 16 colors
  SCREEN 8     EGA 640x200, 16 colors
  SCREEN 9     EGA 640x350, 16 colors
  SCREEN 10    EGA 640x350, 4 colors (monochrome)
  SCREEN 11    VGA 640x480, 2 colors
  SCREEN 12    VGA 640x480, 16 colors
  SCREEN 13    VGA 320x200, 256 colors

Examples:
  go-basic transpile hello.bas                 Print generated Go to stdout
  go-basic transpile hello.bas -o hello.go     Write generated Go to hello.go
  go-basic transpile hello.bas > hello.go      Redirect output to a file
  go-basic compile hello.bas                   Compile to ./hello binary
  go-basic compile hello.bas -o myapp          Compile with custom output name

  # Manual build workflow (needs go-basic v1.1.0 or later):
  mkdir out && cd out && go mod init myapp
  go-basic transpile ../hello.bas -o main.go
  go mod tidy
  go build -o myapp . && ./myapp
`

// transpile translates a BASIC file to Go source. Parse and semantic errors are
// returned as one error with a "file:LINE:COL: message" line for each.
func transpile(inputFile string) (string, error) {
	return transpileFile(inputFile, nil)
}

// transpileFile is transpile with an optional warnings writer. When warnings is
// not nil (--force), parse and semantic errors are written to it and the
// translation continues.
func transpileFile(inputFile string, warnings io.Writer) (string, error) {
	src, err := os.ReadFile(inputFile)
	if err != nil {
		return "", err
	}

	if kind := binaryFormat(src); kind != "" {
		return "", fmt.Errorf("%s: this is %s; save the program as plain text", inputFile, kind)
	}

	p := parser.New(lexer.New(string(src)))
	program := p.ParseProgram()
	if err := joinErrors(inputFile, p.Errors()); err != nil {
		if warnings == nil {
			return "", err
		}
		fmt.Fprintf(warnings, "warning: ignored because of --force:\n%v\n", err)
	}

	resolver := semantic.NewResolver(program)
	table, semErrs := resolver.Resolve()
	if err := joinErrors(inputFile, semErrs); err != nil {
		if warnings == nil {
			return "", err
		}
		fmt.Fprintf(warnings, "warning: ignored because of --force:\n%v\n", err)
	}

	goSrc, err := codegen.New().Generate(program, table)
	if err != nil {
		var e *codegen.Error
		if !errors.As(err, &e) {
			return "", fmt.Errorf("%s: %w", inputFile, err)
		}
		return "", joinErrors(inputFile, []string{fmt.Sprintf("%d:%d: %s", e.Pos.Line, e.Pos.Column, e.Msg)})
	}
	return goSrc, nil
}

// binaryFormat names the format of a source file that is not plain text, or returns "".
func binaryFormat(src []byte) string {
	for _, f := range []struct{ start, kind string }{
		{"\xFF\xFE", "a UTF-16 file"}, {"\xFE\xFF", "a UTF-16 file"},
		{"\xFF", "a tokenised GW-BASIC file (use SAVE \"NAME\",A)"}, {"\xFE", "a protected GW-BASIC file"},
		{"\xFC", "a file in the binary format of QuickBASIC"},
	} {
		if strings.HasPrefix(string(src), f.start) {
			return f.kind
		}
	}
	return ""
}

// joinErrors makes one error from messages that start with "LINE:COL: ", or
// returns nil when there are none.
func joinErrors(inputFile string, msgs []string) error {
	if len(msgs) == 0 {
		return nil
	}
	lines := make([]string, len(msgs))
	for i, m := range msgs {
		lines[i] = inputFile + ":" + m
	}
	return errors.New(strings.Join(lines, "\n"))
}

// options are the arguments of transpile and compile.
type options struct {
	input  string
	output string // the value of -o, or ""
	force  bool
}

// parseArgs reads the arguments after the name of the command.
func parseArgs(args []string) (options, error) {
	var o options
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--force":
			o.force = true
		case a == "-o":
			i++
			if i == len(args) || args[i] == "" || args[i] == "--force" {
				return o, errors.New("option -o needs a file name")
			}
			o.output = args[i]
		case strings.HasPrefix(a, "-"):
			return o, fmt.Errorf("unknown option %s", a)
		case o.input != "":
			return o, fmt.Errorf("unexpected argument %s", a)
		default:
			o.input = a
		}
	}
	if o.input == "" {
		return o, errors.New("missing input file")
	}
	return o, nil
}

// checkOutput returns an error if writing outputFile would overwrite the source,
// also through a link or a name that differs only in case.
func checkOutput(inputFile, outputFile string) error {
	in, err := os.Stat(inputFile)
	if err != nil {
		return err
	}
	if in.IsDir() {
		return fmt.Errorf("%s is a directory", inputFile)
	}
	if out, err := os.Stat(outputFile); err == nil && os.SameFile(in, out) {
		return fmt.Errorf("output %s is the source file itself: choose another name with -o", outputFile)
	}
	return nil
}

// defaultOutput returns the name of the executable for compile without -o.
func defaultOutput(inputFile string) (string, error) {
	base := filepath.Base(inputFile)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	if name == "" {
		return "", fmt.Errorf("%s gives no name for the output: choose one with -o", inputFile)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name, nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes the command line args and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	// --force can also stand before the command.
	force := false
	for len(args) > 0 && args[0] == "--force" {
		args, force = args[1:], true
	}
	if len(args) == 0 {
		fmt.Fprint(stdout, shortUsage)
		return 0
	}

	usage := ""
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprint(stdout, shortUsage)
		fmt.Fprint(stdout, detailedHelp)
		return 0
	case "version", "--version":
		fmt.Fprintln(stdout, "go-basic "+version)
		return 0
	case "transpile":
		usage = "usage: go-basic transpile <file.bas> [-o <file.go>] [--force]"
	case "compile":
		usage = "usage: go-basic compile <file.bas> [-o <output>] [--force]"
	default:
		fmt.Fprintf(stderr, "unknown command: %s\n\n", args[0])
		fmt.Fprint(stdout, shortUsage)
		return 1
	}

	opts, err := parseArgs(args[1:])
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n%s\n", err, usage)
		return 1
	}
	var warnings io.Writer
	if force || opts.force {
		warnings = stderr
	}
	if args[0] == "transpile" {
		err = transpileTo(opts.input, opts.output, warnings, stdout, stderr)
	} else {
		err = compileTo(opts.input, opts.output, warnings, stderr)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// transpileTo is the command transpile. Without an outputFile it prints the Go
// source to stdout.
func transpileTo(inputFile, outputFile string, warnings, stdout, stderr io.Writer) error {
	if outputFile != "" {
		if err := checkOutput(inputFile, outputFile); err != nil {
			return err
		}
	}
	goSrc, err := transpileFile(inputFile, warnings)
	if err != nil {
		return err
	}
	if outputFile == "" {
		_, err := fmt.Fprint(stdout, goSrc)
		return err
	}
	if err := os.WriteFile(outputFile, []byte(goSrc), 0644); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "wrote %s\n", outputFile)
	return nil
}

// compileTo is the command compile.
func compileTo(inputFile, outputFile string, warnings, stderr io.Writer) error {
	if outputFile == "" {
		var err error
		if outputFile, err = defaultOutput(inputFile); err != nil {
			return err
		}
	}
	if runtime.GOOS == "windows" && filepath.Ext(outputFile) == "" {
		outputFile += ".exe" // Windows starts no program without it
	}
	if err := compileFile(inputFile, outputFile, warnings); err != nil {
		return err
	}
	fmt.Fprintf(stderr, "compiled %s -> %s\n", inputFile, outputFile)
	return nil
}
