# Changelog

All notable changes to NEX are recorded here. Versions follow [compatibility.md](docs/specification/compatibility.md).

## [Unreleased]

### Added

- Fixed-size scalar arrays with array literals, by-value parameters/results, bounds-checked indexing and mutable indexed assignments.
- IR verification checks local ownership, register definition order and reachable-block dominance.
- `nex build --timings`, `--stats` and `--emit-optimized-ir`; the JSON build result carries per-stage timings and IR, LLVM IR and executable sizes.

- Benchmarks: 8 kernels in NEX, C, Rust, Go and JavaScript, a runner that verifies identical output and reports medians with warm-up, and results in the README.
- Machine-applicable fixes in diagnostics (`fixes` in JSON, `always`/`maybe`), and `nex fix`.
- `nex fmt`, a formatter that keeps comments and verifies the result parses to the same program.
- `nex context`, a compact project summary for a model's context window.
- `nex mcp`, a Model Context Protocol server.
- `nex check --brief`, one line per diagnostic.
- Wrapping operators `+%`, `-%`, `*%` and `+%=`, `-%=`, `*%=` (integers; never panic), and `--overflow wrap` for `build`, `run`, `llvm` and the MCP `nex_run` tool ([ADR 0012](docs/decisions/0012-opt-in-wrapping-arithmetic.md)). Overflow checks stay the default.
- Benchmarks: an unchecked NEX variant and `printnum`, an output benchmark; SVG charts (light and dark) generated from the results; long program outputs are stored as a hash.
- README header image.

### Changed

- Builds verify the IR before and after the NEX optimizer instead of after every pass (`nex ir`, `nex llvm` and `NEX_VERIFY_EACH=1` keep per-pass verification), and skip per-function summaries they do not use.
- The range analysis looks up facts per register instead of walking every dominating block with facts. On a generated 300-function program, `nex build --release` goes from about 985 ms to about 635 ms.
- An unsuffixed literal in the `then` branch of an `if` takes the type of the `else` branch: `if c { 1 } else { x_i64 }` is `i64`.
- Unknown-name and missing-result errors are no longer reported in a function that has a syntax error.
- The C runtime is compiled once and cached, and the clang version is cached: builds start one process instead of three.
- On Windows, panic messages on standard error end in `\n`, like standard output.
- The runtime writes output through its own buffer instead of C stdio and formats integers itself: printing integers is about 6× faster, and floats about 5× faster (at most three formatting attempts instead of up to 17). Output is flushed per line only when standard output is a console.
- `for` loop increments are no longer overflow-checked; they cannot overflow.

## 0.1.0 (first milestone)

### Added

- Fixed-size scalar arrays with array literals, by-value parameters/results, bounds-checked indexing and mutable indexed assignments.
- IR verification checks local ownership, register definition order and reachable-block dominance.

- Language design: specification for language 0.1 (grammar, type system), design documents for the memory and concurrency models, and ADRs 0001–0011.
- Compiler, written in Go:
  - lexer with newline statement termination, all literal forms, nested comments and Unicode identifiers;
  - parser for the full planned syntax with error recovery and precise spans;
  - semantic analysis for language 0.1: scopes and shadowing, type inference for literals, constant evaluation, mutability and control-flow checks, unused-variable and unnecessary-`mut` warnings, and NEX-E-UNSUP-001 for every unimplemented feature;
  - NEX IR with a verifier, text and JSON output;
  - LLVM backend with overflow, division and shift checks; native builds through clang;
  - C runtime for printing, panics and program start-up.
- `nex` tool: `check`, `build`, `run`, `explain`, `tokens`, `ast`, `ir`, `llvm`, `symbols`, `type`, `version`, with JSON output.
- 36 registered diagnostic codes with explanations and examples; generated reference `ai/COMPILER_ERRORS.md`.
- Tests: lexer and parser unit tests, diagnostic fixtures, native run fixtures at `-O0` and `-O2`, compilation of every documentation example.
- Documentation: guides, language reference, compiler internals, CLI reference, and the `ai/` bundle for agents.
