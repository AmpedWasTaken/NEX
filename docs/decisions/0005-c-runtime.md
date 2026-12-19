# ADR 0005: A minimal runtime written in C

Status: accepted (2026-12-19)

## Context

Generated programs need start-up code, panic reporting and output. The runtime must be small, have no garbage collector, and build for every target clang supports.

## Decision

The runtime is one C file, `runtime/c/nexrt.c`, using only the C standard library. It is embedded in the `nex` binary with `go:embed` and compiled together with each program. It provides `main` (which calls the generated `nex_user_main`), `nex_panic` (message, source location, exit status 101), output functions for the built-in `print`, and string comparison.

## Consequences

- No separate runtime installation; `nex build` is self-contained apart from clang.
- The runtime ABI is internal and may change in any release, because the runtime is always rebuilt with the program.
- As the standard library grows, NEX code will replace most of the C; the C part should stay limited to the platform boundary.
