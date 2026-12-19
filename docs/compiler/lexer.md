# Lexer

Package `compiler/lexer`. Tests: `compiler/lexer/lexer_test.go`.

## Output

`Lex(file, diags)` returns all tokens (ending with `EOF`) and, separately, all comments with their spans; `///` comments are marked as documentation. Token kinds are defined in `compiler/token` and printed by `nex tokens [--json]`.

## Tokens

- Identifiers: a Unicode letter or `_`, then letters, digits, `_`. `_` alone is its own token.
- Keywords: `as break const continue else enum false fn for if impl in let loop match module mut pub return self Self trait true type unsafe use where while`. Reserved: `async await defer ensures extern macro move requires static yield`.
- Integer literals: decimal, `0x`, `0o`, `0b`, with `_` separators and an optional type suffix (`10u8`, `10_u8`). In hex literals `f32`/`f64` are digits, not suffixes.
- Float literals: `1.5`, `1e3`, `2.5e-3`, `1.5f32`. `1..2` is a range and `1.foo` a field access, not floats.
- String literals `"..."` (single line) and character literals `'c'`, with escapes `\n \r \t \\ \" \' \0 \xHH` (HH ≤ 7F) and `\u{H..H}`.
- Comments: `//` to end of line, nested `/* */`.
- A UTF-8 byte-order mark at the start of a file is ignored.

## Statement terminators

At a line break the lexer emits a `Newline` token when:

1. the innermost open bracket is `{`, or there is none;
2. the previous token is an identifier, a literal, `true`, `false`, `self`, `Self`, `return`, `break`, `continue`, `)`, `]`, `}` or `?`; and
3. the next line does not start with `.` (a line starting with `..` does not continue).

A `Newline` is also emitted at end of file under rule 2. Several line breaks produce one token. See [ADR 0003](../decisions/0003-newline-statement-termination.md).

## Positions

Spans are byte offsets. Lines and columns, computed by `source.File.Position`, are 1-based; columns count Unicode code points.

## Errors

NEX-E-LEX-001 to NEX-E-LEX-006. The lexer always reaches end of file; an invalid character becomes an `Invalid` token that the parser skips without a second error.
