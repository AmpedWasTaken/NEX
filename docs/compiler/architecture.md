# Compiler architecture

Compiler version: 0.1.0. See also [ARCHITECTURE.md](../../ARCHITECTURE.md) for the repository layout.

## Pipeline

```
source text
  │  compiler/lexer       tokens + comments, statement terminators inserted
  ▼
tokens
  │  compiler/parser      recursive descent + precedence climbing, error recovery
  ▼
AST (compiler/ast)        every node has a byte span
  │  compiler/semantic    names, types, constants, mutability, unsupported features
  ▼
AST + Info side tables    types, constant values, symbol bindings
  │  compiler/lower       only for error-free files
  ▼
NEX IR (compiler/ir)      typed CFG, verified by ir.Verify
  │  compiler/backend/llvm
  ▼
LLVM IR text (.ll)
  │  compiler/backend/toolchain: clang -O<n> module.ll nexrt.c
  ▼
native executable
```

`compiler/driver` runs these steps for every tool. `compiler/diagnostics` collects errors from all phases in one `Bag`.

## Package dependencies

| Package | Depends on |
|---|---|
| `source` | — |
| `diagnostics` | `source` |
| `token` | `source` |
| `lexer` | `token`, `diagnostics`, `source` |
| `ast` | `token`, `source` |
| `parser` | `lexer`, `ast`, `token`, `diagnostics`, `source` |
| `types` | — |
| `semantic` | `ast`, `types`, `lexer` (literal decoding), `token`, `diagnostics`, `source` |
| `ir` | `source` |
| `lower` | `ast`, `semantic`, `types`, `ir`, `token`, `source` |
| `backend/llvm` | `ir`, `source` |
| `backend/toolchain` | — |
| `driver` | all of the above, `runtime` |

There are no cycles. `ir` knows nothing about the front end and `backend/llvm` knows nothing about NEX syntax, so another backend can be added by consuming `ir` alone.

## Invariants

- The AST is immutable after parsing; later phases record results in side tables keyed by node.
- Lowering runs only when checking produced no errors (`Info.Complete`). The lowerer panics on any construct the checker should have rejected, which turns checker gaps into test failures rather than wrong code.
- Lowered IR must pass `ir.Verify`; the LLVM backend verifies again before emitting.
- Diagnostics are reported, never thrown: every phase continues after errors so one run reports as many problems as possible.

## Phase documentation

[Lexer](lexer.md) · [Parser](parser.md) · [Semantic analysis](semantic-analysis.md) · [IR](ir.md) · [Optimization](optimization.md) · [Backend](backend.md) · [Diagnostics](diagnostics.md)
