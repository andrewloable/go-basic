package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/loabletech/go-basic/internal/codegen"
	"github.com/loabletech/go-basic/internal/lexer"
	"github.com/loabletech/go-basic/internal/parser"
	"github.com/loabletech/go-basic/internal/semantic"
)

const shortUsage = `go-basic — Turbo BASIC / QBasic to Go Transpiler

Usage:
  go-basic transpile <file.bas>                Transpile to Go source (stdout)
  go-basic transpile <file.bas> -o <file.go>   Transpile and write to a file
  go-basic compile <file.bas>                  Compile to executable binary
  go-basic compile <file.bas> -o <output>      Compile with custom output name
  go-basic help                                Show detailed help

Options:
  --force   Print parse and semantic errors as warnings and continue.
            The generated program can be incomplete.

Description:
  Reads a Turbo BASIC or QBasic source file (.bas), parses it, performs
  semantic analysis, and generates equivalent Go source code.

  The generated Go code depends on the runtime library at:
    github.com/loabletech/go-basic/internal/runtime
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
  SCREEN 9     EGA 640x350, 16 colors
  SCREEN 12    VGA 640x480, 16 colors
  SCREEN 13    VGA 320x200, 256 colors

Examples:
  go-basic transpile hello.bas                 Print generated Go to stdout
  go-basic transpile hello.bas -o hello.go     Write generated Go to hello.go
  go-basic transpile hello.bas > hello.go      Redirect output to a file
  go-basic compile hello.bas                   Compile to ./hello binary
  go-basic compile hello.bas -o myapp          Compile with custom output name

  # Manual build workflow:
  mkdir out && cd out && go mod init myapp
  go-basic transpile ../hello.bas -o main.go
  go mod edit -require github.com/loabletech/go-basic@latest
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
		return "", fmt.Errorf("%s: code generation: %w", inputFile, err)
	}
	return goSrc, nil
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

// mustTranspile is transpile for the command line: on failure it prints the
// error to stderr and exits with code 1.
func mustTranspile(inputFile string, force bool) string {
	var warnings io.Writer
	if force {
		warnings = os.Stderr
	}
	goSrc, err := transpileFile(inputFile, warnings)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return goSrc
}

// removeFlag returns args without flag, and whether flag was present.
func removeFlag(args []string, flag string) ([]string, bool) {
	var rest []string
	for _, a := range args {
		if a != flag {
			rest = append(rest, a)
		}
	}
	return rest, len(rest) != len(args)
}

func flagValue(args []string, flag string) string {
	for i, a := range args {
		if a == flag && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func main() {
	args, force := removeFlag(os.Args, "--force")
	if len(args) < 2 {
		fmt.Print(shortUsage)
		os.Exit(0)
	}

	cmd := args[1]

	switch cmd {
	case "help", "--help", "-h":
		fmt.Print(shortUsage)
		fmt.Print(detailedHelp)
		os.Exit(0)

	case "transpile":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "error: missing input file")
			fmt.Fprintln(os.Stderr, "usage: go-basic transpile <file.bas> [-o <file.go>] [--force]")
			os.Exit(1)
		}
		goSrc := mustTranspile(args[2], force)
		if out := flagValue(args[3:], "-o"); out != "" {
			if err := os.WriteFile(out, []byte(goSrc), 0644); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				os.Exit(1)
			}
			fmt.Fprintf(os.Stderr, "wrote %s\n", out)
		} else {
			fmt.Print(goSrc)
		}

	case "compile":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "error: missing input file")
			fmt.Fprintln(os.Stderr, "usage: go-basic compile <file.bas> [-o <output>] [--force]")
			os.Exit(1)
		}
		inputFile := args[2]
		goSrc := mustTranspile(inputFile, force)

		// Determine output binary name.
		outputBin := flagValue(args[3:], "-o")
		if outputBin == "" {
			base := filepath.Base(inputFile)
			outputBin = strings.TrimSuffix(base, filepath.Ext(base))
			if runtime.GOOS == "windows" {
				outputBin += ".exe"
			}
		}

		// Write main.go inside the project tree (temporarily) so it can
		// import internal packages without module boundary issues.
		modRoot, _ := os.Getwd()
		buildDir := filepath.Join(modRoot, ".go-basic-build")
		os.MkdirAll(buildDir, 0755)
		defer os.RemoveAll(buildDir)

		buildMain := filepath.Join(buildDir, "main.go")
		if err := os.WriteFile(buildMain, []byte(goSrc), 0644); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}

		absOut, _ := filepath.Abs(outputBin)
		buildCmd := exec.Command("go", "build", "-o", absOut, ".")
		buildCmd.Dir = buildDir
		buildCmd.Stderr = os.Stderr
		if err := buildCmd.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "error: go build failed: %v\n", err)
			os.Exit(1)
		}

		fmt.Fprintf(os.Stderr, "compiled %s -> %s\n", inputFile, outputBin)

	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		fmt.Print(shortUsage)
		os.Exit(1)
	}
}
