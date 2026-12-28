# go-basic — Turbo BASIC to Go Transpiler

## Project Overview

A compiler that translates Turbo BASIC / QBasic source code into compilable Go programs.
The pipeline: Lexer → Parser → Semantic Analysis → Code Generation (Go transpiler) + Bytecode VM.

## Codebase Structure

```
main.go              CLI entry point (transpile, compile)
compile.go           Builds a generated program into an executable
internal/
  lexer/             Tokenizer: source text → token stream
  parser/            Recursive descent + Pratt parser: tokens → AST
  ast/               AST node definitions (Statement + Expression types)
  semantic/          Type inference, symbol table
  codegen/           Go transpiler: AST → .go source files
  vm/                Bytecode compiler + stack-based VM interpreter
  integration/       Integration tests
  benchmark/         Performance benchmarks
runtime/             Go runtime library (math, strings, I/O, files, errors), imported by generated code
examples/            Turbo BASIC source programs, also used by the tests
docs/                Project documentation
```

## Key Conventions

- **Name mangling**: BASIC `%→_pct`, `&→_lng`, `!→_sng`, `#→_dbl`, `$→_str`. Go reserved words get `b_` prefix.
- **Runtime prefix**: `rt` import alias for `runtime` calls (e.g., `rt.Sin()`, `rt.Left()`).
- **Type mapping**: `%→int16`, `&→int32`, `!→float32`, `#→float64`, `$→string`, default `float32`.
- **Test**: `go test ./...` runs all tests. Parser regression tests are named TestRegression*.
- **Build**: `go build -o go-basic .` then `./go-basic transpile examples/hello.bas`.
- **VM**: only the tests use `internal/vm`; the CLI has no command for it.
- **Limits**: `docs/turbo-basic.md`, section 25. Update it when a limit changes.
- **Git**: never commit or push unless the user asks for exactly that. Leave the changes in the working tree and say what is ready.
- **Rules**: this file is the source of truth; `AGENTS.md` follows it.
- **Task tracker**: `bd` (beads) for issue tracking. `bd list --status open` for current tasks.

## Expert Plugin

The `go-basic-expert` plugin provides the "Turbo BASIC Compiler Expert" skill with deep references on:
- Compiler architecture (lexer, parser, AST, codegen, VM internals)
- Turbo BASIC language (all types, statements, functions, graphics, file I/O)
- Go codegen patterns (type casting, name mangling, emission patterns, known pitfalls)

**First-time setup** (run once inside Claude Code):
```
/plugin install go-basic-expert@go-basic-plugins
```

**Or load without installing** (per-session):
```
claude --plugin-dir .claude/plugins/go-basic-expert
```
