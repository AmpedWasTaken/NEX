# Agent guide

How an AI agent should work with NEX 0.1.

## Workflow

1. Read [ai/LANGUAGE_QUICK_REFERENCE.md](../../ai/LANGUAGE_QUICK_REFERENCE.md) (or [ai/NEX_SYSTEM_PROMPT.md](../../ai/NEX_SYSTEM_PROMPT.md)) once. Assume nothing from other languages: if a feature is not listed there, it does not compile yet.
2. Write the code.
3. Run `nex check --json <file>`. Parse the `diagnostics` array.
4. For each error, read `code`, `message`, the range and `help`. If unclear, run `nex explain <code> --json` and compare `bad_example` with `good_example`.
5. Fix all errors, then re-run. Stop when `success` is `true`.
6. Run `nex run <file>` to execute (requires clang).

## Rules

- Never work around NEX-E-UNSUP-001 by guessing a syntax variant: the feature is not implemented. Rewrite using supported features (for example, separate variables instead of a struct, a chain of `if`/`else if` instead of `match`).
- Do not mix integer types; convert with `as`. Give a type annotation when a literal should not default to `i32`.
- Prefer fixing the first error in a file first: later errors may be consequences.
- Treat warnings as defects to fix (unused variables: remove them or prefix with `_`).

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
