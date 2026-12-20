# ADR 0004: Integer overflow panics in every build mode

Status: accepted (2026-12-19); amended by [ADR 0012](0012-opt-in-wrapping-arithmetic.md), which adds opt-in wrapping

## Context

C makes signed overflow undefined; Rust panics in debug builds and wraps in release builds; Go and Zig (ReleaseFast) wrap or treat it as illegal behavior. "No undefined behavior in safe code" rules out C's choice. A behavior that differs between debug and release makes tests and production disagree.

## Decision

`+`, `-`, `*`, unary `-`, `/` and `%` on integers panic on overflow, and `/`/`%` panic on division by zero, in all build modes. Shifts by at least the bit width panic. These semantics belong to NEX IR operations; the LLVM backend implements them with `llvm.*.with.overflow` intrinsics and explicit compare-and-branch. Constant folding applies the same rules and reports would-be panics as compile errors (NEX-E-CONST-002).

## Consequences

- Programs behave identically at every optimization level; the test suite runs native tests at `-O0` and `-O2` to verify it.
- There is a run-time cost (typically small; LLVM removes checks it can prove unnecessary). Explicit wrapping and saturating operations will be provided by the standard library for code that needs them.
