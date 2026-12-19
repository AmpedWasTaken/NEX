# ADR 0001: Implement the compiler in Go, in independent packages

Status: accepted (2026-12-19)

## Context

The project specification requires a Go implementation with clear package boundaries and no circular dependencies.

## Decision

The compiler is a set of Go packages under `compiler/`, each owning one phase: `source`, `diagnostics`, `token`, `lexer`, `ast`, `parser`, `types`, `semantic`, `ir`, `lower`, `backend/llvm`, `backend/toolchain`, and `driver`, which runs the pipeline. Dependencies point only forward through the pipeline (see ARCHITECTURE.md); `ir` does not depend on the front end, and `backend/llvm` depends only on `ir`.

The compiler uses only the Go standard library. `go/constant` (arbitrary-precision constants) is used for compile-time evaluation.

## Consequences

- `go build ./...` produces the whole toolchain; no cgo, no LLVM headers.
- The CLI, and later the LSP and MCP servers, call `driver`, so all tools see identical compiler results.
