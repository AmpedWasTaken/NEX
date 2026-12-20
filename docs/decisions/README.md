# Architecture Decision Records

Each record states a decision, its context, and its consequences. Records are never deleted; a decision that changes gets a new record that supersedes the old one.

| # | Decision | Status |
|---|---|---|
| [0001](0001-compiler-in-go.md) | Implement the compiler in Go, in independent packages | accepted |
| [0002](0002-llvm-via-textual-ir.md) | Reach LLVM through textual IR and clang, not LLVM bindings | accepted |
| [0003](0003-newline-statement-termination.md) | Newlines end statements; no mandatory semicolons | accepted |
| [0004](0004-integer-overflow-traps.md) | Integer overflow panics in every build mode | accepted |
| [0005](0005-c-runtime.md) | A minimal runtime written in C, embedded in the compiler | accepted |
| [0006](0006-ownership-model.md) | Ownership with inferred lifetimes and no references in data structures | accepted (design) |
| [0007](0007-stable-diagnostic-codes.md) | Stable diagnostic codes with JSON output | accepted |
| [0008](0008-unsupported-is-an-error.md) | Parsed-but-unimplemented features are compile errors | accepted |
| [0009](0009-builtins-before-stdlib.md) | `print`, `println`, `panic`, `assert` as intrinsics until the standard library exists | accepted |
| [0010](0010-tested-documentation.md) | Documentation examples are compiled by the test suite | accepted |
| [0011](0011-type-declaration-syntax.md) | `type Name = { ... }` for structs, `.` for all paths | accepted |
| [0012](0012-opt-in-wrapping-arithmetic.md) | Wrapping operators `+%` `-%` `*%` and `--overflow wrap`; checks stay the default | accepted |
