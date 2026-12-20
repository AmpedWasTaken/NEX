# ADR 0012: Opt-in wrapping arithmetic

Status: accepted (2026-12-20). Amends [ADR 0004](0004-integer-overflow-traps.md).

## Context

ADR 0004 made integer overflow panic in every build. The benchmarks ([benchmarks/](../../benchmarks/README.md)) measured the cost: NEX ties C and Rust built with overflow checks, but where checked arithmetic is on the hot path (`fib`, `collatz`) it is about 1.5× slower than C and Rust release builds, which do not check. With the checks removed, NEX's code is as fast as clang's and rustc's (measured). Hashes, random number generators and checksums need wrapping arithmetic on purpose, and ADR 0004 left that to a standard library that does not exist yet.

## Decision

1. Checked arithmetic stays the default in every build. A program that does not ask for wrapping never wraps.
2. The operators `+%`, `-%` and `*%` and the assignments `+%=`, `-%=` and `*%=` wrap (two's complement) and never panic. They apply to integers only. Constant folding wraps them too.
3. `nex build`, `nex run` and `nex llvm` accept `--overflow wrap`, which makes `+`, `-`, `*` and unary `-` on integers wrap in the whole program. The default is `--overflow panic`. Division by zero, `MIN / -1` and out-of-range shifts still panic, as in Rust release builds, and overflow found during constant evaluation is still a compile error.

## Consequences

- Code that needs wrapping says so at the operator, and safety-critical code keeps its checks even when performance matters elsewhere.
- `--overflow wrap` gives C and Rust release speed for programs whose authors accept the risk. The benchmarks report both modes.
- A program can behave differently under `--overflow wrap` (wrap instead of panic). Tests should run in the default mode.
- `+%` cannot appear in valid code with another meaning: `%` has no prefix form, so the tokens are unambiguous.
