# Agent guide

How an AI agent should work with NEX 0.1.

## Workflow

1. Read [ai/LANGUAGE_QUICK_REFERENCE.md](../../ai/LANGUAGE_QUICK_REFERENCE.md) (or [ai/NEX_SYSTEM_PROMPT.md](../../ai/NEX_SYSTEM_PROMPT.md)) once. Assume nothing from other languages: if a feature is not listed there, it does not compile yet.
2. Write the code.
3. Run `nex fix <file>`: it applies the safe fixes (missing `mut`, `{` on the wrong line, ...) and re-checks.
4. Run `nex check --brief <file>` (one line per diagnostic) or `nex check --json <file>` (parse the `diagnostics` array). For each error, read `code`, `message`, the range, `help` and `fixes`. A `maybe` fix is the likely intent: apply it if it matches what you meant (`nex fix --all` applies all of them). If unclear, run `nex explain <code> --json` and compare `bad_example` with `good_example`.
5. Fix all errors, then re-run. Stop when `success` is `true`.
6. Run `nex fmt <file>`, then `nex run <file>` to execute (requires clang).

With an MCP client, the same loop is `nex_reference` once, then `nex_check`, `nex_fix` and `nex_run` ([mcp-server.md](mcp-server.md)). To start on existing code, read `nex context <dir>` first.

## Rules

- Never work around NEX-E-UNSUP-001 by guessing a syntax variant: the feature is not implemented. Rewrite using supported features (for example, separate variables instead of a struct, a chain of `if`/`else if` instead of `match`).
- Do not mix integer types; convert with `as`. Give a type annotation when a literal should not default to `i32`.
- Prefer fixing the first error in a file first: later errors may be consequences.
- Treat warnings as defects to fix (unused variables: remove them or prefix with `_`).
- Errors that follow a syntax error in the same function are not reported; fix the syntax error and check again.

## Common mistakes

| Mistake | Code | Fix |
|---|---|---|
| `let x = 1` then `x += 1` | NEX-E-MUT-001 | `let mut x = 1` |
| `int`, `string`, `float` | NEX-E-NAME-003 | `i32`, `str`, `f64` |
| `a + b` with `i32` and `i64` | NEX-E-TYPE-004 | `a as i64 + b` |
| `{` on the line after `fn f()` | NEX-E-PARSE-001 | put `{` on the same line |
| line starting with `+ b` | NEX-E-PARSE-001 | break lines after the operator |
| `5` as the last line of a function returning `()` | NEX-E-TYPE-005 | remove it, or declare a result type |
| `struct`, `match`, `Vec`, `String`, `&x` | NEX-E-UNSUP-001 | not available in 0.1 |
