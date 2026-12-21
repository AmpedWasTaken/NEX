# NEX language specification

Language version **0.1**. This file is the entry point to the specification; the normative text is in [docs/specification/](docs/specification/).

| Part | Document | Status |
|---|---|---|
| Lexical structure and grammar | [grammar.ebnf](docs/specification/grammar.ebnf), [lexer.md](docs/compiler/lexer.md) | normative for 0.1 |
| Types, expressions, statements, evaluation | [type-system.md](docs/specification/type-system.md) | normative for 0.1 |
| Ownership, borrowing, lifetimes | [memory-model.md](docs/specification/memory-model.md) | design; not implemented |
| Concurrency | [concurrency-model.md](docs/specification/concurrency-model.md) | design draft |
| Versioning and stability | [compatibility.md](docs/specification/compatibility.md) | normative |
| Diagnostics | [diagnostics.md](docs/compiler/diagnostics.md), [ai/COMPILER_ERRORS.md](ai/COMPILER_ERRORS.md) | normative for 0.1 |
| Rationale | [docs/decisions/](docs/decisions/README.md) | ADRs |

## Conformance

A program is a valid NEX 0.1 program if it matches the grammar, satisfies the rules of type-system.md, and uses only features marked as implemented. A conforming compiler must reject every other program with at least one error diagnostic; it must never accept a program that uses an unimplemented feature (NEX-E-UNSUP-001, [ADR 0008](docs/decisions/0008-unsupported-is-an-error.md)).

The grammar describes the full planned syntax. Productions marked `[unsupported]` parse but are rejected in 0.1.

## Summary of 0.1

- Source files are UTF-8. A newline ends a statement when the line could end there ([ADR 0003](docs/decisions/0003-newline-statement-termination.md)).
- Declarations: `module`, `fn`, `const`, with `pub` and `///` docs.
- Types: fixed-size scalar arrays `[T; N]`, `bool`, `i8`–`i64`, `isize`, `u8`–`u64`, `usize`, `f32`, `f64`, `char`, `str`, `()`, `!`.
- Expressions: array literals and checked indexing, literals, names, calls, unary and binary operators, `as` casts, blocks, `if`/`else`, `while`, `loop`, `for` over integer ranges, `break`, `continue`, `return`.
- Integer arithmetic is checked; overflow, division by zero and out-of-range shifts panic (exit status 101). Constants are evaluated at compile time with the same rules ([ADR 0004](docs/decisions/0004-integer-overflow-traps.md)). Wrapping is opt-in: the operators `+%`, `-%`, `*%`, or `--overflow wrap` for a whole program ([ADR 0012](docs/decisions/0012-opt-in-wrapping-arithmetic.md)).
- Built-ins: `print`, `println`, `panic`, `assert` ([ADR 0009](docs/decisions/0009-builtins-before-stdlib.md)).
