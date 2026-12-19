# ADR 0009: Built-in functions until the standard library exists

Status: accepted (2026-12-19)

## Decision

`print`, `println`, `panic` and `assert` are compiler intrinsics in v0.1. They accept the printable built-in types directly. When traits (`Display`) and modules exist, they move to the standard library prelude with the same names and call syntax, so existing programs keep compiling.

## Consequences

Top-level items cannot use these names (NEX-E-NAME-005). There is no string formatting or concatenation yet; programs print values one at a time.
