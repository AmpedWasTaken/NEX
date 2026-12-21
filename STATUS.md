# NEX status

Compiler **0.1.0**, language **0.1**. Last updated: 2026-12-21.

This file is the authoritative list of what works. If documentation elsewhere disagrees, this file and the test suite are right.

## Implemented

Every item below is covered by tests (`go test ./...`).

| Area | Feature |
|---|---|
| Lexer | identifiers (Unicode), keywords, all integer forms (`0x`, `0o`, `0b`, `_`, suffixes), floats, strings and chars with escapes, nested block comments, `///` doc comments, newline statement termination |
| Parser | the full surface syntax in [grammar.ebnf](docs/specification/grammar.ebnf), with error recovery and precise spans |
| Declarations | `module`, `fn` (with `pub`, `mut` parameters, `///` docs), `const` (top level) |
| Types | `bool`, `i8`–`i64`, `isize`, `u8`–`u64`, `usize`, `f32`, `f64`, `char`, `str`, `()`, `!` |
| Arrays | fixed-size scalar arrays `[T; N]`, literals, copies, function arguments and results, `usize` indexing, mutable element and compound assignments; out-of-bounds accesses always panic |
| Bindings | `let`, `let mut`, type annotations, shadowing, `let _ = ...` |
| Expressions | literals, calls, arithmetic, wrapping arithmetic (`+%` `-%` `*%`), bitwise, comparison, logical (short-circuit), `as` casts, blocks, `if`/`else` as expressions, `str` equality |
| Control flow | `while`, `loop`, `for` over integer ranges `a..b` and `a..=b`, `break`, `continue`, `return` |
| Constants | compile-time evaluation with run-time semantics, any declaration order, cycle detection |
| Safety checks | integer overflow, division/remainder by zero, `MIN / -1`, out-of-range shifts: compile error in constants, panic (exit 101) at run time, in every optimization level. `--overflow wrap` turns off the overflow checks of `+`, `-`, `*` and negation only |
| Built-ins | `print`, `println`, `panic`, `assert` |
| Diagnostics | 36 stable codes, text, one-line (`--brief`) and JSON output, help text, machine-applicable fixes (`always`/`maybe`), `nex explain`; errors caused by a syntax error in the same function are not reported |
| Tools | `nex check`, `fix`, `fmt`, `build`, `run`, `explain`, `context`, `mcp`, `tokens`, `ast`, `ir`, `llvm`, `symbols`, `type`, `version` |
| MCP server | `nex mcp`: stdio JSON-RPC, protocol 2024-11-05 to 2025-06-18, tools `nex_reference`, `nex_check`, `nex_fix`, `nex_format`, `nex_run`, `nex_explain`, `nex_symbols`, `nex_type_at`, `nex_inspect` |
| Formatter | `nex fmt`: canonical layout, keeps comments, idempotent on every `.nex` file in the repository, verified to preserve the program |
| Optimizer | optional O1–O3 IR passes, SSA/phi verification, range-proven arithmetic checks, reference IR interpreter; indexed array locals stay in storage |
| Backend | NEX IR with verifier → optional IR optimizer → LLVM IR text → clang; C runtime, compiled once and cached; no overflow check on `for` loop increments, which cannot overflow |
| Runtime | buffered output written directly to the file descriptor (line-buffered on a terminal), own integer formatting, shortest round-trip floats |
| Benchmarks | 8 kernels and an output benchmark against C (clang, gcc), Rust, Go and Node.js, with checked and unchecked variants; results in the [README](README.md#benchmarks) |

## Partially implemented

| Feature | What is missing |
|---|---|
| `module` | names the module; there is no multi-file compilation and no `use` |
| `pub` | recorded and reported by `nex symbols`; no effect until modules exist |
| `-g` | debug information for the runtime only, not for NEX code |
| `--target` | passed through to LLVM/clang; only the host target is tested |
| `nex check` on several files | each file is checked separately |

## Designed, not implemented (rejected with NEX-E-UNSUP-001)

Structs, enums, `match`, tuples, nested arrays, compile-time array values, slices, references and the ownership/borrow checker, generics, traits and `impl`, methods, closures, `Result`/`Option`/`?`, `use` and modules, `unsafe`, local `let` without a value, assignment to fields or non-variable index targets, `for` over non-ranges, `break` with a value, `const` inside functions (currently a syntax error), standard library, concurrency.

Not implemented commands (they exit with status 2): `new`, `init`, `add`, `remove`, `update`, `install`, `test`, `doc`, `clean`, `api`. No LSP server or package manager.

## Test status

Full run: `go test -count=1 ./...` — 691 tests passed, 0 skipped, 0 failed on Linux x86-64 (Go 1.25.5, clang 19.1.7).

| Suite | Result |
|---|---|
| `go vet ./...` | clean |
| Lexer and parser unit tests | pass |
| Check fixtures (`tests/testdata/check`, 12 files) | pass |
| Fixes: each fix kind applied and re-checked; safe fixes never add errors | pass |
| Formatter: golden output, idempotence and program preservation on every `.nex` file | pass |
| CLI exit codes, `fmt`, `fix`, MCP protocol and tools | pass |
| Diagnostic registry examples and coverage | pass |
| Lowering and LLVM emission of all run fixtures | pass |
| Documentation examples: compile / expected errors | pass |
| Native run fixtures at NEX `-O0` through `-O3`, documentation and example outputs | pass on Linux x86-64 with clang 19.1.7; the earlier scalar-only suite passed on Windows with clang 23.1.7 |

## Known bugs and limitations

- **`-0.0` in constants:** compile-time float evaluation cannot represent negative zero; `const Z: f64 = -0.0` has the value `0`. A `-0.0` literal outside a constant is correct.
- **Diagnostics after syntax errors:** in a function with a syntax error, unknown-name errors and the missing-result error are not reported (they are usually caused by code the parser skipped); other errors in that function still are.
- **Arrays:** scalar elements only, by-value copies, maximum 65536 elements per array; no heap allocation or slicing. Large stack allocations can exhaust the stack.
- **Windows:** clang needs the MSVC linker and Windows SDK; without them `nex build` fails with NEX-E-BUILD-002 and clang's message.
- **Performance:** with `--overflow wrap` NEX ties clang-compiled C and Rust on the benchmarks; by default it ties C and Rust compiled with overflow checks, which is about 1.5× slower where checked arithmetic is on the hot path (`fib`, `collatz`). gcc is faster than all LLVM-based compilers on `fib`. The benchmarks cover scalar code and integer output only, because the published measurements predate fixed-size array support and the new optimizer. Heap storage is not implemented.

See [TODO.md](TODO.md) for technical debt and [ROADMAP.md](ROADMAP.md) for what comes next.
