# Compiler Architecture Reference

Detailed phase-by-phase guide to the go-basic compiler internals.

## Phase 1: Lexer (`internal/lexer/`)

### Token Types

The lexer produces tokens classified into these groups:

**Literals**: `TOKEN_INTEGER`, `TOKEN_LONG`, `TOKEN_SINGLE`, `TOKEN_DOUBLE`, `TOKEN_STRING`, `TOKEN_IDENTIFIER`

**Operators**: `TOKEN_PLUS`, `TOKEN_MINUS`, `TOKEN_STAR`, `TOKEN_SLASH`, `TOKEN_BACKSLASH` (integer div), `TOKEN_CARET` (exponent), `TOKEN_MOD`

**Comparison**: `TOKEN_EQ`, `TOKEN_NE` (`<>`), `TOKEN_LT`, `TOKEN_GT`, `TOKEN_LE`, `TOKEN_GE`

**Logical**: `TOKEN_AND`, `TOKEN_OR`, `TOKEN_NOT`, `TOKEN_XOR`, `TOKEN_EQV`, `TOKEN_IMP`

**Punctuation**: `TOKEN_LPAREN`, `TOKEN_RPAREN`, `TOKEN_COMMA`, `TOKEN_SEMICOLON`, `TOKEN_COLON`, `TOKEN_HASH` (`#`)

**Type suffixes**: Consumed as part of the identifier token. The identifier `A$` is one TOKEN_IDENTIFIER with Literal="A$".

**Special**: `TOKEN_EOL` (end of line — significant in BASIC), `TOKEN_EOF`, `TOKEN_ILLEGAL`

**Keywords**: Keyword tokens including `TOKEN_PRINT`, `TOKEN_FOR`, `TOKEN_IF`, `TOKEN_SUB`, `TOKEN_FUNCTION`, `TOKEN_DIM`, `TOKEN_GOTO`, `TOKEN_GOSUB`, etc. Each BASIC keyword has its own token type for fast dispatch in the parser.

**Metacommands**: `TOKEN_META_DYNAMIC` (`$DYNAMIC`), `TOKEN_META_STATIC` (`$STATIC`), `TOKEN_META_IF` (`$IF`), `TOKEN_META_ELSE` (`$ELSE`), `TOKEN_META_ENDIF` (`$ENDIF`), `TOKEN_META_INCLUDE` (`$INCLUDE`).

### Scanner Design

- Hand-written, single-pass, O(n)
- Case-insensitive keyword matching (all source uppercased for lookup)
- Newlines are significant tokens (TOKEN_EOL) — BASIC statements end at EOL
- The `.` character is emitted as TOKEN_ILLEGAL — used by the parser for struct field access
- Colon `:` separates multiple statements on one line
- `'` (apostrophe) starts a comment, equivalent to REM

### Key Functions

- `NextToken()` — main dispatch loop: skip whitespace, peek char, produce token
- `readNumber()` — handles integers, floats, scientific notation
- `readSpecialRadix()` — handles hex (&H), octal (&O) and binary (&B)
- `readString()` — consumes "..." string literals
- `readIdentOrKeyword()` — reads identifier, checks keyword table, attaches type suffix

## Phase 2: Parser (`internal/parser/`)

### Architecture: Recursive Descent + Pratt (TDOP)

**Statement parsing** uses recursive descent: `parseStatement()` is a large switch on `curToken.Type` that dispatches to specialized parsers (`parseForStatement()`, `parseIfStatement()`, `parseSubDeclaration()`, etc.).

**Expression parsing** uses Pratt parsing (Top-Down Operator Precedence): `parseExpression(precedence)` calls a prefix handler for the current token, then loops calling infix handlers while the next operator's binding power exceeds the current precedence.

### Precedence Levels

```
PREC_LOWEST = 1   // default
PREC_IMP    = 2   // IMP (logical implication)
PREC_EQV    = 3   // EQV (logical equivalence)
PREC_XOR    = 4   // XOR
PREC_OR     = 5   // OR
PREC_AND    = 6   // AND
PREC_NOT    = 7   // NOT (prefix)
PREC_REL    = 8   // =, <>, <, >, <=, >=
PREC_ADD    = 9   // +, - (also string concatenation)
PREC_MOD    = 10  // MOD
PREC_IDIV   = 11  // \ (integer division)
PREC_MUL    = 12  // *, /
PREC_UNARY  = 13  // - (prefix)
PREC_POWER  = 14  // ^ (from left to right)
```

### Critical Function: parseIdentifierExpression()

This function resolves the ambiguity of `NAME(args)` — which could be:
1. **Builtin function call**: `CHR$(65)`, `LEFT$(s$, 5)`, `SIN(x)`
2. **User function call**: `FNHypot(a, b)` (DEF FN functions have "FN" prefix)
3. **Array access**: `A(3)`, `Matrix(i, j)`
4. **Simple variable**: `X`, `Name$`

Resolution order:
1. Strip the type suffix from the name
2. If the name is a field of a record (`P.X`): FieldAccessExpression node
3. If followed by `(`:
   - a name of an unsupported function that the program defines itself (`p.ownNames`): ArrayAccess node
   - `isBuiltinFunction(name)`, with or without the suffix: FunctionCall node
   - name starts with "FN": FunctionCall node (DEF FN call)
   - otherwise: ArrayAccess node. A call of a user FUNCTION is one too; the later phases tell them apart
4. If not followed by `(`: Identifier node
5. After creating the node, check for `.` (TOKEN_ILLEGAL) for struct field access, as in `A(1).X`

### Unsupported Statements and Functions

`unsupported.go` lists the functions that go-basic does not have (`DIR$`, `INP`, ...). The parser
reports them, `EXIT` outside of its block, `$INCLUDE` and `ON TIMER GOSUB`, so both backends
reject them with the position in the BASIC source.

### AST Node Catalog

#### Expression Nodes

| Node | Fields | Example |
|------|--------|---------|
| `NumberLiteral` | Value float64, NumType int | `42`, `3.14` |
| `StringLiteral` | Value string | `"Hello"` |
| `Identifier` | Name, TypeSuffix string | `X`, `Name$` |
| `BinaryExpr` | Left, Right Expression, Operator string | `A + B` |
| `UnaryExpr` | Operator string, Operand Expression | `-X`, `NOT flag` |
| `FunctionCall` | Name string, Args []Expression | `SIN(x)`, `LEFT$(s$, 5)` |
| `ArrayAccess` | Name, TypeSuffix string, Indices []Expression | `A(3)`, `M(i, j)` |
| `FieldAccessExpression` | Object Expression, Field string | `point.X` |

#### Statement Nodes (partial list of key ones)

| Node | Purpose |
|------|---------|
| `LetStatement` | Variable assignment: `LET X = expr` or `X = expr`; also a SUB call, as an assignment of a FunctionCall to its own name |
| `PrintStatement` | PRINT with items (expressions, separators) |
| `ForStatement` | FOR/NEXT loop with Counter, Start, End, Step, Body |
| `IfStatement` | IF/THEN/ELSE with Condition, ThenBlock, ElseIfClauses, ElseBlock |
| `WhileStatement` | WHILE/WEND loop |
| `DoLoopStatement` | DO/LOOP with optional WHILE/UNTIL |
| `SelectCaseStatement` | SELECT CASE with Cases list |
| `GotoStatement` | GOTO target (label or line number) |
| `GosubStatement` | GOSUB target |
| `ReturnStatement` | RETURN (from GOSUB) |
| `SubDeclaration` | SUB definition with Name, Params, Body |
| `FunctionDeclaration` | FUNCTION definition with return type |
| `DefFnDeclaration` | DEF FN function, one line or a block |
| `DimStatement` | DIM array declarations |
| `ReadStatement` | READ var1, var2 (from DATA pool); also INPUT and LINE INPUT (`IsInput`) |
| `DataStatement` | DATA val1, val2, ... |
| `FileInputStatement` | INPUT #n, var |
| `OpenStatement` | OPEN file FOR mode AS #n |
| `CloseStatement` | CLOSE #n |
| `OnComputedGotoStatement` | ON expr GOTO l1, l2, l3 |
| `OnComputedGosubStatement` | ON expr GOSUB l1, l2, l3 |
| `RemStatement` | Comment (REM or ') |
| `FieldAssignStatement` | Struct field assignment: `p.X = 10` |

## Phase 3: Semantic Analysis (`internal/semantic/`)

Builds a symbol table with variable types inferred from:
1. Explicit type suffixes (A% → int16)
2. DIM declarations with AS clauses
3. DEFINT, DEFLNG, DEFSNG, DEFDBL, DEFSTR; without them SINGLE

The `SymbolTable` is passed to the codegen to resolve variable types.

## Phase 4a: Code Generation (`internal/codegen/`)

### Pre-pass: collectLabelsAndData()

Before emitting code, scans the entire AST to collect:
- **Labels**: line numbers and string labels that exist in the source
- **Referenced labels**: GOTO/GOSUB/ON GOTO/ON GOSUB targets (only these get emitted as Go labels)
- **DATA values**: all DATA statement values collected into a single pool

### Emission Order

1. Package declaration and imports
2. Import suppressor lines
3. Package-level variables: SHARED and CONST names, `rng`, `errState`, `fm`, the DATA pool (each only if needed)
4. `func main()`, which only calls `rt.RunMain(basicMain)`
5. `func basicMain()`: declarations of all variables, then the top-level statements in source order
6. SUB/FUNCTION/DEF FN definitions as separate Go functions

### Label Emission Strategy

Only labels that a jump references are emitted in Go (Go compile error for unused labels).
Labels use the format `label_Name`, or `line_123` for line numbers.

### The Default Catch-All

Any AST node without a dedicated case in `emitStatement()` falls through to:
```go
default:
    g.writeLinef("// TODO: %s", s.TokenLiteral())
```
A new statement needs its case ABOVE this default. Without it the program loses the statement
without a message.

## Phase 4b: Bytecode VM (`internal/vm/`)

Secondary backend, used only by the tests. Compiles the AST to stack-based bytecode with opcodes
like `OpPush`, `OpPop`, `OpAdd`, `OpSub`, `OpCall`, `OpJmp`, `OpJmpFalse` (see `opcodes.go`).

The VM has a value stack and a call stack, and calls the functions of `runtime/` for the
built-ins. It supports SUB, FUNCTION, records, INPUT, `SHELL` and sequential files. It does not
support `ON ERROR`, random files (`FIELD`, `GET`, `PUT`) and drawing: these are compile errors.
`SCREEN`, `CLS`, `COLOR` and sound have no effect. The full list is in `docs/turbo-basic.md`,
section 25.
