# Roadmap

Each milestone has measurable exit criteria. A milestone is done only when its criteria are met on `main` with the full test suite passing. Status is tracked in [STATUS.md](STATUS.md).

## M1 — Prototype compiler (Phase 1) — *done*

Exit criteria:
- [x] Language 0.1 specified: grammar, type system; memory and concurrency models designed.
- [x] Lexer and parser for the full planned syntax, with error recovery.
- [x] Checker for the 0.1 subset; every other feature rejected with NEX-E-UNSUP-001.
- [x] NEX IR, LLVM backend, C runtime.
- [x] `nex run examples/hello.nex` works on Windows x86-64 (clang 23.1.7).
- [x] Every documentation example compiled by the test suite.

## M2 — Continuous integration and portability — *next*

- CI on Linux x86-64, Windows x86-64 and macOS ARM64 running `go test ./...` with clang installed.
- All native run fixtures pass on all three.
- Release binaries for the three platforms.
- A fuzz test for lexer and parser that runs for 10 minutes without a crash.

## M3 — Data types (Phase 2)

- Structs (`type X = {...}`), field access and struct literals.
- Enums with payloads and exhaustive `match` (missing-variant error names the variant).
- [ ] Tuples and nested arrays.
- [x] Fixed-size scalar arrays with bounds-checked indexing, copies and indexed assignment.
- `Option` and `Result` in the prelude; `?` operator; unused `Result` is an error.
- Methods (`impl` blocks without traits).
- Exit: a 500-line test program using all of these passes at `-O0` and `-O2`; each feature has spec text, errors and tested documentation.

## M4 — Ownership and borrowing (Phase 3)

- Move semantics and use-after-move errors (NEX-E-OWN-*).
- Shared and mutable references with borrow checking (NEX-E-BRW-*).
- Deterministic drops; heap types `Box`, `String`, `Vec` with an allocator.
- `unsafe` blocks and raw pointers.
- Exit: the examples in [memory-model.md](docs/specification/memory-model.md) all produce the documented results; a corpus of 50 known-invalid programs is rejected; no program in the run suite leaks memory under a leak checker.

## M5 — Generics, traits and the standard library core (Phase 4)

- Generic functions and types by monomorphization; traits with static dispatch.
- `std.io`, `std.fs`, `std.collections`, `std.math`, `std.process`, `std.env`, `std.time`, `std.test`.
- `nex test`.
- Exit: the standard library is written in NEX with tests and documented with tested examples.

## M6 — Packages and tooling (Phase 6)

- `nex.toml`, multi-file modules and `use`, `nex new`/`init`/`add`/`remove`/`update`, lockfile with checksums.
- [x] `nex fmt` (idempotent on the whole repository).
- `nex doc`.
- LSP server: diagnostics, hover, go to definition, completion.

## M7 — AI integration (Phase 5)

- [x] `nex context`, structured fix-its in diagnostics, `nex fix`.
- [x] MCP server with the tools in [mcp-server.md](docs/ai/mcp-server.md).
- `nex api`.
- Exit: an agent benchmark (a fixed set of tasks) where agents using the MCP server succeed measurably more often than without it.

## M8 — Performance and concurrency (Phases 7–8)

- IR optimization passes (overflow-check and bounds-check elimination, inlining).
- [x] Benchmarks against C and Rust equivalents, published with method and hardware ([benchmarks/](benchmarks/README.md)).
- Benchmarks with arrays and heap data once M3 and M4 land.
- Threads, `Send`/`Sync`, channels, `parallel.map`.
- Debug information for NEX code.

Formal verification (`requires`/`ensures`) and self-hosting are long-term research items, not scheduled.
