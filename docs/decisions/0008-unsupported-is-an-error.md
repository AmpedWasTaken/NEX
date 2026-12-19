# ADR 0008: Parsed-but-unimplemented features are compile errors

Status: accepted (2026-12-19)

## Context

The parser implements the full planned surface syntax so that its design is validated early and tools can parse future code. The checker and backend implement less.

## Decision

The checker reports NEX-E-UNSUP-001, naming the feature, for every construct it cannot fully check and compile. It never skips or approximates them. When a function's type depends on an unsupported construct, the dependent errors are suppressed to avoid cascades.

## Consequences

`nex check` is honest: a program that passes it compiles and behaves as specified. Documentation examples of planned features are marked `unsupported` or `planned` and are verified to stay rejected until the feature lands.
