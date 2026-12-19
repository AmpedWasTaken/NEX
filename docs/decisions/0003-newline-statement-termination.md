# ADR 0003: Newlines end statements

Status: accepted (2026-12-19)

## Context

The specification's examples have no semicolons and put struct fields and match arms on separate lines. Statement termination must be predictable for code generators, which often emit multi-line calls and method chains.

## Decision

The lexer inserts a NEWLINE terminator at a line break when (1) the innermost open bracket is `{` or there is none, (2) the previous token can end an expression (identifier, literal, `true`/`false`/`self`/`Self`, `return`/`break`/`continue`, `)`, `]`, `}`, `?`), and (3) the next line does not begin with `.` (method-chain continuation). `;` is also a terminator.

This is Go's rule with two additions: line breaks inside `(...)` and `[...]` never terminate (so multi-line argument lists need no trailing comma), and a leading `.` continues the previous line.

## Consequences

- A line ending in a binary operator continues. A line *starting* with a binary operator does not: `a` followed by a line `+ b` is a syntax error, because NEX has no unary `+`. The formatter (planned) will always break after operators.
- `{` must be on the same line as `fn ...`, `if ...`, `while ...`. The parser reports a targeted error when it is not.
- `else` may start the line after `}` (the parser looks past one terminator for `else`).
