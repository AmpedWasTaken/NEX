# ADR 0002: Reach LLVM through textual IR and clang

Status: accepted (2026-12-19)

## Context

The specification requires an LLVM backend. Options: (a) cgo bindings to the LLVM C API, (b) a pure-Go LLVM IR library, (c) emitting textual `.ll` and invoking `clang`.

## Decision

Option (c). `compiler/backend/llvm` writes LLVM IR text from NEX IR. `compiler/backend/toolchain` locates `clang` (`NEX_CLANG`, then `PATH`, then the default install location) and runs `clang -O<n> module.ll nexrt.c -o program`, which also links the C runtime with the platform's C library.

## Consequences

- The compiler builds and its front end and IR are fully testable without LLVM installed; only native builds need clang.
- Textual IR is stable across LLVM releases in practice; the emitted subset (opaque pointers, overflow intrinsics, `fpto*i.sat`) requires LLVM 15+.
- Process start-up and parsing of `.ll` cost a few hundred milliseconds per build. If this matters, a later ADR may switch to bitcode or bindings behind the same `backend/llvm` interface.
- Optimization levels map directly to clang's `-O0`..`-O3`.
