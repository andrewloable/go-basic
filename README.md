# go-basic

A Turbo BASIC / QBasic to Go transpiler. Compiles classic `.bas` files into standalone Go programs.

```basic
10 PRINT "HELLO WORLD"
20 FOR I = 1 TO 5
30   PRINT "COUNT:"; I
40 NEXT I
50 END
```

becomes a Go program with this body (`rt` is the runtime library of go-basic):

```go
rt.Out.Hold()
rt.Out.Item("HELLO WORLD")
rt.Out.Newline()
{
	end_0 := float32(5)
	step_0 := float32(1)
	for I = float32(1); (step_0 >= 0 && I <= end_0) || (step_0 < 0 && I >= end_0); I += step_0 {
		rt.Out.Hold()
		rt.Out.Item("COUNT:")
		rt.Out.Item(I)
		rt.Out.Newline()
	}
}
rt.EndProgram(true)
os.Exit(0)
```

## In Action

The classic QBasic Gorillas game, compiled from the original `.bas` source and running as a native Go binary:

![QBasic Gorillas running via go-basic](images/gorillas.gif)

## Features

- Parser for Turbo BASIC and QBasic, tested with the QBasic Gorillas game; see [Known Limitations](#known-limitations)
- Go source code output, or a native executable in one step
- Graphics runtime — SCREEN modes, sprites (GET/PUT), CIRCLE, LINE, PAINT, DRAW, PALETTE
- Audio support — SOUND and PLAY commands
- Bytecode VM — a second backend, used only by the tests; there is no command for it
- Runtime library — Go implementations of BASIC builtins (`LEFT$`, `MID$`, `SIN`, `PRINT USING`, etc.)
- Comments in the code that explain how compilers work

### Language Support

| Category | Supported |
|----------|-----------|
| Control flow | `IF/THEN/ELSE/ELSEIF`, `FOR/NEXT`, `WHILE/WEND`, `DO/LOOP`, `SELECT CASE`, `GOTO`, `GOSUB/RETURN` |
| Procedures | `SUB`, `FUNCTION`, `DEF FN`, `DECLARE`, `CALL` |
| Variables | Integer (`%`), Long (`&`), Single (`!`), Double (`#`), String (`$`) |
| Arrays | `DIM`, `REDIM`, `ERASE`, multi-dimensional |
| Data | `DATA`, `READ`, `RESTORE` |
| I/O | `PRINT`, `INPUT`, `LINE INPUT`, `PRINT USING`, `WRITE` |
| File I/O | `OPEN`, `CLOSE`, `PRINT#`, `INPUT#`, `WRITE#`, sequential/random/binary |
| String functions | `LEFT$`, `RIGHT$`, `MID$`, `CHR$`, `ASC`, `STR$`, `VAL`, `INSTR`, `UCASE$`, `LCASE$`, `LTRIM$`, `RTRIM$`, `HEX$`, `OCT$`, `BIN$`, `STRING$`, `SPACE$` |
| Math functions | `ABS`, `SGN`, `INT`, `FIX`, `SQR`, `SIN`, `COS`, `TAN`, `ATN`, `EXP`, `LOG`, `RND`, `CINT`, `CLNG`, `CSNG`, `CDBL` |
| User types | `TYPE...END TYPE` with field access |
| Graphics | `SCREEN`, `CIRCLE`, `LINE`, `PSET`, `PRESET`, `PAINT`, `DRAW`, `GET`, `PUT`, `PALETTE`, `COLOR`, `VIEW`, `WINDOW`, `CLS` |
| Sound | `SOUND`, `PLAY` |
| Turbo BASIC extensions | `DO/LOOP`, `EXIT`, `SELECT CASE`, `INCR/DECR`, `$DYNAMIC`, `$IF/$ENDIF` |

## Quick Start

### Prerequisites

- [Go 1.24+](https://go.dev/dl/)

#### Platform Dependencies

The tool itself and BASIC programs that only use text need nothing but Go. Programs with graphics use [Ebiten](https://ebitengine.org/), and programs with `SOUND` or `PLAY` use [Oto](https://github.com/ebitengine/oto). On most systems these work out of the box, but Linux requires a few system packages to build such programs and to run the tests:

**macOS** — No extra dependencies needed.

**Windows** — No extra dependencies needed.

**Linux (Debian/Ubuntu)**:
```bash
sudo apt-get install libc6-dev libgl1-mesa-dev libxcursor-dev libxi-dev libxinerama-dev libxrandr-dev libxxf86vm-dev libasound2-dev pkg-config
```

**Linux (Fedora)**:
```bash
sudo dnf install mesa-libGL-devel libXcursor-devel libXi-devel libXinerama-devel libXrandr-devel libXxf86vm-devel alsa-lib-devel pkg-config
```

On Linux a program with graphics also needs a display (an X server or XWayland) when it runs. On a computer without a screen, start it with `xvfb-run`. Text programs run without a display.

### Build

```bash
git clone https://github.com/andrewloable/go-basic.git
cd go-basic
go build -o go-basic .
```

### Run Tests

```bash
go test ./...
```

## Usage

```
go-basic transpile <file.bas>                Transpile to Go source (stdout)
go-basic transpile <file.bas> -o <file.go>   Transpile and write to a file
go-basic compile <file.bas>                  Compile to executable binary
go-basic compile <file.bas> -o <output>      Compile with custom output name
go-basic version                             Show the version
go-basic help                                Show detailed help
```

Parse and semantic errors are printed as `file.bas:LINE:COL: message` and stop the command with exit code 1. Add `--force` to print them as warnings and continue; the generated program can then be incomplete.

### Commands

#### `compile` — Compile a BASIC program to a native binary

Transpiles the `.bas` file to Go and builds it into a standalone executable in one step. The output binary name defaults to the input filename without the extension. If that is the source file itself (a source without an extension), choose another name with `-o`: `compile` and `transpile` never overwrite the source.

```bash
# Compile gorilla.bas → ./gorilla
./go-basic compile examples/gorilla.bas

# Compile with a custom output name
./go-basic compile examples/gorilla.bas -o mygame

# Run the compiled program
./gorilla
```

`compile` works in any directory: the tool contains the sources of the runtime library. It needs the [Go toolchain](https://go.dev/dl/). The first compile of a program with graphics or sound also needs network access (or a filled Go module cache), because Go downloads the Ebiten and Oto modules, and it takes longer than later ones.

#### `transpile` — Transpile to Go source code

Generates Go source code from a BASIC program. Useful for inspecting the generated code, making manual edits, or integrating into a larger Go project.

```bash
# Print generated Go source to stdout
./go-basic transpile examples/gorilla.bas

# Write to a file
./go-basic transpile examples/gorilla.bas -o gorilla.go

# Redirect to a file
./go-basic transpile examples/gorilla.bas > gorilla.go
```

Delete `gorilla.go` afterwards, or write it to another directory: in the root of this repository it breaks `go build` and `go test`.

#### `help` — Show detailed help

Displays the full help including all supported BASIC features, screen modes, and examples.

```bash
./go-basic help
```

### Supported Screen Modes

| Mode | Resolution | Colors | Hardware Origin |
|------|-----------|--------|-----------------|
| SCREEN 0 | Text 80x25 | 16 | Text mode |
| SCREEN 1 | 320x200 | 4 | CGA |
| SCREEN 2 | 640x200 | 2 | CGA |
| SCREEN 7 | 320x200 | 16 | EGA |
| SCREEN 8 | 640x200 | 16 | EGA |
| SCREEN 9 | 640x350 | 16 | EGA |
| SCREEN 10 | 640x350 | 4 | EGA, monochrome |
| SCREEN 11 | 640x480 | 2 | VGA |
| SCREEN 12 | 640x480 | 16 | VGA |
| SCREEN 13 | 320x200 | 256 | VGA/MCGA |

### Manual Build Workflow

If you prefer to transpile and build separately (e.g., to customize the Go code before compiling):

```bash
mkdir myproject && cd myproject
go mod init myapp
../go-basic transpile ../examples/gorilla.bas -o main.go
go mod tidy
go build -o myapp .
./myapp
```

This needs go-basic v1.1.0 or later: `go mod tidy` downloads its package `github.com/andrewloable/go-basic/runtime`. In older versions that package was internal, and Go does not let other modules import it.

## How It Works

The compiler follows a classical multi-stage pipeline:

```
Source (.bas)  →  Lexer  →  Parser  →  Semantic Analysis  →  Code Generator  →  Output (.go)
```

**Lexer** (`internal/lexer/`) — Hand-written scanner. Converts source text into a stream of typed tokens. Handles BASIC keywords, type suffixes (`%`, `&`, `!`, `#`, `$`), string literals, numbers (decimal, hex `&H`, octal `&O`), and line structure.

**Parser** (`internal/parser/`) — Recursive descent for statements, Pratt parsing (TDOP) for expressions. Resolves the ambiguity between function calls, array accesses, and variable references. Produces a typed AST.

**AST** (`internal/ast/`) — Abstract syntax tree with Statement and Expression node types. Later phases walk the tree using Go type-switches (visitor pattern without the boilerplate).

**Semantic Analysis** (`internal/semantic/`) — Builds a symbol table with inferred types from variable suffixes, `DIM` declarations, and assignment context.

**Code Generator** (`internal/codegen/`) — Tree-walking transpiler that emits Go source code. Maps BASIC constructs to Go equivalents. Uses a runtime library for BASIC-specific features.

**Runtime** (`runtime/`) — Pure Go implementations of BASIC builtins: math functions, string operations, file I/O, formatted output, and system functions.

**Bytecode VM** (`internal/vm/`) — Second backend. Compiles the AST to stack-based bytecode and interprets it. The command line cannot start it; the integration tests compare its output with the output of the compiled programs.

## Project Structure

```
main.go               CLI entry point (transpile / compile)
compile.go            Builds a generated program in a temporary module
embed.go              Runtime sources that are embedded in the tool
internal/
  lexer/              Tokenizer
  parser/             Recursive descent + Pratt parser
  ast/                AST node definitions
  semantic/           Type inference and symbol table
  codegen/            Go code generator (transpiler)
  vm/                 Bytecode compiler and interpreter
  integration/        End-to-end tests
  benchmark/          Performance benchmarks
runtime/              BASIC runtime library, imported by generated programs
  math.go             ABS, SIN, SQR, RND, etc.
  strings.go          LEFT$, MID$, CHR$, STR$, etc.
  print.go            PRINT items, zones and number text
  io.go               PRINT USING, LOCATE, CLS, COLOR
  fileio.go           File I/O (OPEN, CLOSE, PRINT#, etc.)
  graphics.go         SCREEN, PSET, LINE, CIRCLE, PAINT, GET/PUT, etc.
  system.go           TIMER, DATE$, ENVIRON$, etc.
  errors.go           ON ERROR / RESUME support
examples/             BASIC source programs
docs/                 Documentation
images/               Screenshots and demos
```

## Current Status

All programs in `examples/` transpile, and the generated Go code compiles. Two tests check this:

- `TestTranspileExamples` in `main_test.go`
- `TestCheckExamplesBuild` in `internal/integration/check_examples_test.go`

## Known Limitations

- `compile` needs the Go toolchain on the computer.
- `RUN`, `CHAIN` and `SHELL` without a command are not supported. They are compile errors.
- `$INCLUDE` is a compile error, also in the comment form of QBasic (`'$INCLUDE: 'file'`).
- `ON KEY`, `ON TIMER` and the other event traps are compile errors, and so are `KEY(n) ON` and `TIMER ON`.
- Blanks around keywords are needed in most places: `1TO5` and `THEN100` work, but `PRINT5` and `FORI=1` are names.
- There is no DOS memory: `PEEK` returns 0 and `POKE` does nothing.
- A variable that is passed to a parameter of another numeric type is written back only when the procedure returns.
- A `SUB` cannot take a 1-D array in one call and a 2-D array in another.
- `PUT` of a variable-length string to a `RANDOM` file does not write the 2-byte length that QuickBASIC writes.

The [full list](docs/turbo-basic.md#25-limits-of-go-basic) has more statements, and what the bytecode VM lacks.

## Examples

The `examples/` directory contains BASIC programs from hello world to the QBasic Gorillas game.

```bash
# Try these
./go-basic compile examples/gorilla.bas
./go-basic compile examples/circle_draw.bas
./go-basic compile examples/fibonacci.bas
```

## Contributing

Contributions are welcome. [docs/build.md](docs/build.md) lists the commands. Start with `internal/lexer/token.go` and follow the pipeline.

## Learning Compiler Design

These files have comments that explain the compiler concepts:

- **Lexical analysis** — `internal/lexer/lexer.go` explains scanning, tokens, and keywords
- **Parsing** — `internal/parser/parser.go` covers recursive descent, Pratt parsing, and precedence
- **AST design** — `internal/ast/ast.go` explains node hierarchies and the visitor pattern
- **Code generation** — `internal/codegen/codegen.go` walks through tree-walking transpilation
- **Virtual machines** — `internal/vm/` demonstrates bytecode compilation and stack-based execution

## License

MIT

## Acknowledgments

Inspired by Borland Turbo BASIC (1987) and Microsoft QBasic (1991). Built for anyone who remembers the joy of `RUN`.
