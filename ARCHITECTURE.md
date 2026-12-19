# Architecture

The NEX compiler is written in Go using only the standard library ([ADR 0001](docs/decisions/0001-compiler-in-go.md)). It generates textual LLVM IR and calls clang to produce executables ([ADR 0002](docs/decisions/0002-llvm-via-textual-ir.md)).

Detailed pipeline description: [docs/compiler/architecture.md](docs/compiler/architecture.md).

```
.nex ─► lexer ─► parser ─► AST ─► semantic ─► lower ─► NEX IR ─► backend/llvm ─► .ll ─► clang ─► executable
                                     │                                                    ▲
                                     └──── diagnostics (text / JSON) ◄── all phases        └── runtime/c/nexrt.c
```

## Repository layout

| Path | Contents |
|---|---|
| `cmd/nex/` | the `nex` command-line tool |
| `compiler/source/` | source files, spans, line/column positions |
| `compiler/token/` | token kinds and keywords |
| `compiler/lexer/` | tokenizer, statement-terminator insertion, literal decoding |
| `compiler/ast/` | syntax tree, JSON encoding, tree walking |
| `compiler/parser/` | recursive-descent parser with error recovery |
| `compiler/types/` | type representation |
| `compiler/semantic/` | name resolution, type checking, constant evaluation |
| `compiler/ir/` | NEX IR: definitions, printer, JSON, verifier |
| `compiler/lower/` | AST → NEX IR |
| `compiler/backend/llvm/` | NEX IR → LLVM IR text |
| `compiler/backend/toolchain/` | locating and invoking clang |
| `compiler/diagnostics/` | diagnostic codes registry, rendering |
| `compiler/driver/` | runs the pipeline for the CLI and tests |
| `runtime/` | the C runtime, embedded into the compiler |
| `internal/version/` | version numbers |
| `internal/docgen/` | generators for documentation derived from code |
| `scripts/gendocs/` | regenerates generated documentation |
| `tests/` | end-to-end tests: check fixtures, native run fixtures, documentation examples |
| `examples/`, `ai/examples/` | example programs (tested) |
| `docs/` | documentation and specification |
| `ai/` | the bundle for AI agents |

Directories named in the project plan for later phases (`compiler/ownership`, `compiler/borrow`, `compiler/optimize`, `std/`, `tools/`, `mcp/`, `lsp/`, `package-manager/`, `formatter/`, `benchmarks/`) do not exist yet; they will be created with their first real code.

## Principles

- Phases communicate only through the AST, `semantic.Info`, NEX IR and diagnostics.
- Every phase keeps going after errors; the AST and Info are total, with `Bad*` nodes and the `Invalid` type absorbing errors.
- Output is deterministic: diagnostics are sorted, maps are never iterated for output without sorting.
- The checker is the only judge of validity; later phases assume a valid program and panic otherwise, so a checker gap becomes a test failure, not a miscompilation.
