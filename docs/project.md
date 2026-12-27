# Turbo BASIC Compiler in Go

go-basic translates Turbo BASIC and QBasic source code into Go programs.

---

## What It Does

It reads a `.bas` file and writes a Go program that does the same. The generated code uses a runtime library for BASIC features such as `LEFT$()`, `SIN()` and `PRINT USING`.

Supported, among others:

- Control flow: `IF/THEN/ELSE`, `FOR/NEXT`, `WHILE/WEND`, `DO/LOOP`, `SELECT CASE`
- Procedures: `SUB`, `FUNCTION`, `DEF FN`, `GOSUB/RETURN`
- Data: `DIM` arrays, `DATA/READ`, user-defined `TYPE` structs
- I/O: `PRINT`, `INPUT`, `OPEN/CLOSE`, sequential and random file access
- String and math functions: `MID$`, `CHR$`, `SQR`, `RND`, etc.
- Graphics and sound: `SCREEN`, `LINE`, `CIRCLE`, `PLAY`, etc.
- Turbo BASIC extensions: `DO/LOOP`, `EXIT`, `SELECT CASE`, `INCR/DECR`, metacommands

What is missing is listed in [Limits of go-basic](turbo-basic.md#25-limits-of-go-basic).

The bytecode VM in `internal/vm` is a second backend. Only the tests use it; the command line cannot start it.

---

## How It's Built

The compiler is a pipeline:

```
Source (.bas)
    |  Lexer        Break source into tokens
    v
Token stream
    |  Parser       Build an abstract syntax tree
    v
AST
    |  Semantic     Infer types, build symbol table
    v
Annotated AST
    |  Codegen      Walk the tree, emit Go source
    v
Output (.go)
```

The parser uses recursive descent for statements and Pratt parsing (top-down operator precedence) for expressions. Every BASIC keyword has its own token type.

The code generator is a tree-walking transpiler. It visits each AST node and writes the equivalent Go code into a buffer. BASIC constructs that have no direct Go equivalent (like `GOSUB`, `DATA/READ`, or graphics commands) are handled by the runtime library or by generated helper code.

---

## Project Layout

```
main.go               Command-line tool
compile.go            Builds a generated program into an executable
internal/
  lexer/              Scanner — characters to tokens
  parser/             Parser — tokens to syntax tree
  ast/                Syntax tree node definitions
  semantic/           Type analysis
  codegen/            Go code generator
  vm/                 Bytecode compiler and interpreter
  integration/        End-to-end tests
runtime/              Runtime library (math, strings, I/O, files), imported by generated code
examples/             BASIC source programs, also used by the tests
```

---

## Running It

```bash
# Build the tool
go build -o go-basic .

# Translate a BASIC program to Go
./go-basic transpile examples/hello.bas

# Build an executable and run it
./go-basic compile examples/hello.bas -o hello
./hello
```

---

## License

MIT

---

See [build.md](build.md) for the build and test commands.
