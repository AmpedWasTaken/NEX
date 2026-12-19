# Syntax

Language version: 0.1. Status: implemented. Normative grammar: [grammar.ebnf](../specification/grammar.ebnf).

## Purpose

NEX's syntax is small and regular, so that it is easy to read and to generate correctly.

## Syntax

- **Comments:** `// line`, `/* block */` (block comments nest), `/// documentation` attached to the next item.
- **Identifiers:** letters, digits and `_`, not starting with a digit. Unicode letters are allowed. `_` alone is a wildcard.
- **Statements end at a newline** or `;`. Put two statements on one line with `;`.
- **Blocks** use `{ }`. The opening `{` goes on the same line as `fn`, `if`, `while`, `for` or `loop`.
- **Naming conventions:** `snake_case` for functions, variables and modules; `UpperCamelCase` for types; `SCREAMING_SNAKE_CASE` for constants.

## Semantics

A line break ends a statement only if the line could end there: after a name, a literal, `)`, `]`, `}`, `?`, `return`, `break` or `continue`, and only when not inside `(...)` or `[...]`. So these continue onto the next line:

```nex
fn total(a: i32, b: i32, c: i32) -> i32 {
    let sum = a +
        b +
        c
    sum
}

fn main() {
    println(total(
        1,
        2,
        3
    ))
}
```

```output
6
```

A line that starts with `.` continues the previous line, for method chains (once methods exist).

## Valid examples

```nex fragment
let a = 1; let b = 2
let c = a * (b +
    3)
println(c)
if c > 5 { println("big") } else { println("small") }
```

## Invalid examples

Two statements on one line without `;`:

```nex error=NEX-E-PARSE-002
fn main() {
    let a = 1 let b = 2
}
```

Comparisons do not chain:

```nex error=NEX-E-PARSE-003
fn between(a: i32, b: i32, c: i32) -> bool {
    a < b < c
}
```

## Compiler behavior

The lexer inserts terminators (docs/compiler/lexer.md); the parser recovers at statement and declaration boundaries and reports every syntax error it can find in one run.

## Error messages

NEX-E-LEX-001..006 for lexical errors, NEX-E-PARSE-001..005 for syntax errors. See [COMPILER_ERRORS.md](../../ai/COMPILER_ERRORS.md).

## Limitations

- A line that *starts* with a binary operator does not continue the previous line; break lines after operators.
- `{` on the line after `fn f()` is an error.

## Related features

[Variables](variables.md), [Control flow](control-flow.md), [ADR 0003](../decisions/0003-newline-statement-termination.md).

## Version compatibility

Introduced in 0.1.
