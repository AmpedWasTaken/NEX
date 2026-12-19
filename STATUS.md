# NEX status

Compiler **0.1.0**, language **0.1**. Last updated: 2026-12-19.

This file is the authoritative list of what works. If documentation elsewhere disagrees, this file and the test suite are right.

## Implemented

Every item below is covered by tests (`go test ./...`).

| Area | Feature |
|---|---|
| Lexer | identifiers (Unicode), keywords, all integer forms (`0x`, `0o`, `0b`, `_`, suffixes), floats, strings and chars with escapes, nested block comments, `///` doc comments, newline statement termination |
| Parser | the full surface syntax in [grammar.ebnf](docs/specification/grammar.ebnf), with error recovery and precise spans |
| Declarations | `module`, `fn` (with `pub`, `mut` parameters, `///` docs), `const` (top level) |
| Types | `bool`, `i8`–`i64`, `isize`, `u8`–`u64`, `usize`, `f32`, `f64`, `char`, `str`, `()`, `!` |
| Bindings | `let`, `let mut`, type annotations, shadowing, `let _ = ...` |
| Expressions | literals, calls, arithmetic, bitwise, comparison, logical (short-circuit), `as` casts, blocks, `if`/`else` as expressions, `str` equality |
| Control flow | `while`, `loop`, `for` over integer ranges `a..b` and `a..=b`, `break`, `continue`, `return` |
| Constants | compile-time evaluation with run-time semantics, any declaration order, cycle detection |
| Safety checks | integer overflow, division/remainder by zero, `MIN / -1`, out-of-range shifts: compile error in constants, panic (exit 101) at run time, in every optimization level |
| Built-ins | `print`, `println`, `panic`, `assert` |
| Diagnostics | 36 stable codes, text and JSON output, help text and suggestions (“did you mean”), `nex explain` |
| Tools | `nex check`, `build`, `run`, `explain`, `tokens`, `ast`, `ir`, `llvm`, `symbols`, `type`, `version` |
| Backend | NEX IR with verifier → LLVM IR text → clang; C runtime |

## Partially implemented

| Feature | What is missing |
|---|---|
| `module` | names the module; there is no multi-file compilation and no `use` |
| `pub` | recorded and reported by `nex symbols`; no effect until modules exist |
| `-g` | debug information for the runtime only, not for NEX code |
| `--target` | passed through to LLVM/clang; only the host target is tested |
| `nex check` on several files | each file is checked separately |

## Designed, not implemented (rejected with NEX-E-UNSUP-001)

Structs, enums, `match`, tuples, arrays, slices, references and the ownership/borrow checker, generics, traits and `impl`, methods, closures, `Result`/`Option`/`?`, `use` and modules, `unsafe`, local `let` without a value, assignment to fields/indexes, `for` over non-ranges, `break` with a value, `const` inside functions (currently a syntax error), standard library, concurrency.

Not implemented commands (they exit with status 2): `new`, `init`, `add`, `remove`, `update`, `install`, `test`, `fmt`, `doc`, `clean`, `context`, `api`. No MCP server, LSP server, package manager or formatter.

## Test status

| Suite | Result |
|---|---|
| `go vet ./...` | clean |
| Lexer and parser unit tests | pass |
| Check fixtures (`tests/testdata/check`, 10 files) | pass |
| Diagnostic registry examples and coverage | pass |
| Lowering and LLVM emission of all run fixtures | pass |
| Documentation examples: compile / expected errors | pass |
| Native run fixtures (17 programs × `-O0`, `-O2`), documentation and example outputs | **not yet run**: clang was not installed when this was written, so these tests were skipped |

## Known bugs and limitations

- **`if` branch inference:** without an expected type, an integer literal in the `then` branch fixes the type before the `else` branch is seen: `let y = if c { 1 } else { x_i64 }` is a type error. Workaround: annotate `let y: i64` or write `1i64`.
- **`-0.0` in constants:** compile-time float evaluation cannot represent negative zero; `const Z: f64 = -0.0` has the value `0`. A `-0.0` literal outside a constant is correct.
- **Diagnostics after syntax errors:** a syntax error inside a function can be followed by type errors that result from it.
- **NEX IR verifier** does not check that definitions dominate uses (lowering always produces valid IR, but the verifier would not catch a bug there).
- **Native builds unverified:** the generated LLVM IR is checked structurally, but no executable has been built and run yet.
- **Windows:** clang needs the MSVC linker and Windows SDK; without them `nex build` fails with NEX-E-BUILD-002 and clang's message.
- No performance work or benchmarks exist yet. No claims about performance are made.

See [TODO.md](TODO.md) for technical debt and [ROADMAP.md](ROADMAP.md) for what comes next.
