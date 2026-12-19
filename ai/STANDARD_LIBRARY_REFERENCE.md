# Standard library reference

NEX 0.1 has **no standard library**. There is no `use`, no I/O beyond printing, no collections, no strings beyond `str` literals.

## Built-in functions

| Function | Parameters | Result | Notes |
|---|---|---|---|
| `print` | one value of type `bool`, integer, float, `char` or `str` | `()` | no newline |
| `println` | none, or one such value | `()` | adds `\n` |
| `panic` | `message: str` | `!` (never returns) | prints `panic: message` and the location to stderr, exits 101 |
| `assert` | `condition: bool`, optional `message: str` | `()` | panics if false |

Built-in names cannot be redefined (NEX-E-NAME-005).

Planned standard library modules are listed in [docs/standard-library/overview.md](../docs/standard-library/overview.md).
