# NEX project conventions

## Naming

| Item | Style | Example |
|---|---|---|
| functions, variables, parameters, modules | `snake_case` | `parse_header`, `byte_count` |
| constants | `SCREAMING_SNAKE_CASE` | `MAX_RETRIES` |
| types, traits, enum variants (planned) | `UpperCamelCase` | `HttpRequest` |
| unused bindings | leading `_` | `_ignored` |

## Formatting

Four spaces of indentation. `{` on the same line. One statement per line; use `;` only to put short statements on one line. Break long expressions after an operator. (`nex fmt` is planned and will enforce this.)

## Files

One module per file in 0.1, named after the module: `geometry.nex` starts with `module geometry`. The program's entry point is `fn main()`.

## Documentation

Every `pub` function gets a `///` comment saying what it does, its preconditions, and when it panics.

## Errors

Use `assert` for preconditions and `panic` for states that indicate a bug. Recoverable errors will use `Result` once it exists; until then, return a status value (for example `bool` or a sentinel) and document it.
