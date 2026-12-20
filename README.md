<p align="center">
  <img src="docs/assets/header.svg" alt="NEX: Written by AI, for AI. A small, explicit systems language that compiles to native code through LLVM." width="100%">
</p>

# NEX

**Written by AI, for AI.**

NEX is a systems programming language designed and implemented by an AI coding agent, for AI coding agents to read, write and repair. It is small and explicit, compiles to native code through LLVM, and has a compiler that speaks JSON.

> **Status: early prototype (compiler 0.1.0, language 0.1).** A core subset compiles to native executables through LLVM: functions, integer/float/bool/char/str values, `let`/`mut`, `if`/`while`/`loop`/`for`, constants, and overflow-checked arithmetic. Structs, enums, generics, traits, ownership checking, modules and the standard library are designed but **not implemented**, and the compiler rejects them with an explicit error. See [STATUS.md](STATUS.md).

```nex
/// Returns the n-th Fibonacci number.
fn fib(n: u64) -> u64 {
    let mut a: u64 = 0
    let mut b: u64 = 1
    for _ in 0..n {
        let next = a + b
        a = b
        b = next
    }
    a
}

fn main() {
    print("fib(90) = ")
    println(fib(90))
}
```

```output
fib(90) = 2880067194370816120
```

## Written by AI

The language design, the compiler, the runtime, the test suite, the benchmarks and every page of documentation in this repository were written by an AI coding agent, directed and reviewed by a human maintainer.

An AI-written compiler is only worth using if its claims can be checked, so NEX holds itself to one rule: **nothing is claimed that is not tested.** Every NEX code block in the documentation is compiled by the test suite and its printed output compared; every diagnostic code has an example that must trigger it; every native test program runs at two optimization levels; every benchmark program must print the same answer in every language before its time counts. Features that are designed but not built are rejected by the compiler with an explicit error instead of being half-accepted.

## For AI

<!-- FOR-AI:START -->
- **Small, regular language.** One way to write most things, explicit types on every function, no implicit conversions, no macros or operator overloading, newline rules that fit on one line. A model can hold the whole language in its context: the [quick reference](ai/LANGUAGE_QUICK_REFERENCE.md) is one page.
- **Diagnostics made for machines.** Stable codes (`NEX-E-TYPE-004`), exact ranges, help text and a JSON form for every error (`nex check --json`). `nex explain <code>` returns an explanation with a failing and a corrected example.
- **The compiler repairs code.** Diagnostics carry fixes as exact text edits, marked `always` (safe) or `maybe` (likely intent). `nex fix` applies them and re-checks; `--all` includes the likely ones. Errors that only follow from a syntax error are not reported.
- **One canonical layout.** `nex fmt` formats code and proves the result parses to the same program, so agents never spend tokens on style.
- **Context in one call.** `nex context <dir>` returns every signature, doc comment and diagnostic plus the language reference, sized for a context window. `nex check --brief` prints one line per diagnostic.
- **An MCP server.** `nex mcp` exposes reference, check, fix, format, run, explain, symbols, type-at and inspect as tools ([setup](ai/MCP_SETUP.md)).
- **Questions the compiler can answer.** `nex symbols` (signatures and docs), `nex type file:line:col`, `nex ast`, `nex ir`, `nex llvm`, all with JSON output.
- **A ready-made agent bundle.** [ai/](ai/README.md): a system prompt, a quick reference, all compiler errors, conventions and tested examples.
<!-- FOR-AI:END -->

## Goals

- **Predictable for humans and AI:** one obvious way to write things, explicit types at function boundaries, no implicit conversions, no hidden control flow.
- **Safe by default:** integer overflow, division by zero and invalid shifts are checked in every build; wrapping is opt-in, per operator (`+%`, `-%`, `*%`) or per program (`--overflow wrap`); memory safety through ownership and borrowing (designed in [memory-model.md](docs/specification/memory-model.md), not yet implemented).
- **Native performance:** compiled through LLVM, no garbage collector, no required runtime beyond a small C support library. On the [benchmarks](#benchmarks) below, NEX built with `--overflow wrap` runs at the speed of C and Rust release builds, and by default (overflow-checked) at the speed of C and Rust built with overflow checks. Its buffered output runtime prints integers several times faster than idiomatic C, Rust and Go.
- **Tooling for agents:** every diagnostic has a stable code, a precise range, machine-applicable fixes and a JSON form; the compiler answers questions about programs and serves them over MCP.

## Quick start

Requires Go 1.22+, and LLVM/clang 15+ for building executables.

```powershell
git clone https://github.com/AmpedWasTaken/NEX
cd NEX
go build -o nex.exe ./cmd/nex
./nex.exe run examples/hello.nex
```

Other commands: `nex check`, `nex fix`, `nex fmt`, `nex build`, `nex explain`, `nex context`, `nex mcp`, `nex tokens`, `nex ast`, `nex ir`, `nex llvm`, `nex symbols`, `nex type`. See [docs/tooling/cli.md](docs/tooling/cli.md).

## Benchmarks

The same nine programs written in NEX, C, Rust, Go and JavaScript: eight compute kernels and one output benchmark. Every program must print exactly the same output as the others before its time counts. NEX 0.1 has no arrays, heap or strings yet, so these kernels exercise scalar arithmetic, branches, loops and calls only; memory-heavy benchmarks will be added with those features.

<!-- BENCHMARKS:START -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/results/summary-dark.svg">
  <img alt="Bar chart of the geometric mean of time relative to the fastest program, lower is better: NEX 1.20×, NEX (unchecked) 1.09×, C (clang) 1.49×, C (clang, checked) 1.66×, C (gcc) 1.27×, Rust 1.23×, Rust (checked) 1.36×, Go 1.41×, JavaScript (Node.js) 3.30×." src="benchmarks/results/summary-light.svg" width="100%">
</picture>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/results/benchmarks-dark.svg">
  <img alt="Small multiples of horizontal bar charts, lower is better. collatz (fastest 337 ms): NEX 1.77×, NEX (unchecked) 1.14×, C (clang) 1.14×, C (clang, checked) 1.77×, C (gcc) 1.00×, Rust 1.14×, Rust (checked) 1.76×, Go 1.71×, JavaScript (Node.js) 21×. fib (fastest 166 ms): NEX 2.63×, NEX (unchecked) 1.73×, C (clang) 1.73×, C (clang, checked) 2.92×, C (gcc) 1.00×, Rust 1.73×, Rust (checked) 2.64×, Go 3.11×, JavaScript (Node.js) 6.56×. gcd (fastest 193 ms): NEX 1.02×, NEX (unchecked) 1.02×, C (clang) 1.02×, C (clang, checked) 1.02×, C (gcc) 1.00×, Rust 1.02×, Rust (checked) 1.03×, Go 1.03×, JavaScript (Node.js) 1.47×. leibniz (fastest 510 ms): NEX 1.00×, NEX (unchecked) 1.00×, C (clang) 1.00×, C (clang, checked) 1.00×, C (gcc) 1.00×, Rust 1.00×, Rust (checked) 1.00×, Go 1.01×, JavaScript (Node.js) 1.22×. mandelbrot (fastest 515 ms): NEX 1.01×, NEX (unchecked) 1.00×, C (clang) 1.97×, C (clang, checked) 1.97×, C (gcc) 1.00×, Rust 1.00×, Rust (checked) 1.02×, Go 1.01×, JavaScript (Node.js) 1.11×. modhash (fastest 1012 ms): NEX 1.06×, NEX (unchecked) 1.06×, C (clang) 1.05×, C (clang, checked) 1.06×, C (gcc) 1.00×, Rust 1.03×, Rust (checked) 1.03×, Go 1.17×, JavaScript (Node.js) 4.95×. primes (fastest 162 ms): NEX 1.00×, NEX (unchecked) 1.00×, C (clang) 1.01×, C (clang, checked) 1.00×, C (gcc) 1.00×, Rust 1.01×, Rust (checked) 1.00×, Go 1.04×, JavaScript (Node.js) 1.34×. printnum (fastest 49.1 ms): NEX 1.03×, NEX (unchecked) 1.00×, C (clang) 8.65×, C (clang, checked) 8.65×, C (gcc) 8.32×, Rust 3.11×, Rust (checked) 3.24×, Go 3.11×, JavaScript (Node.js) 7.76×. xorshift (fastest 914 ms): NEX 1.00×, NEX (unchecked) 1.00×, C (clang) 1.00×, C (clang, checked) 1.00×, C (gcc) 1.00×, Rust 1.00×, Rust (checked) 1.00×, Go 1.03×." src="benchmarks/results/benchmarks-light.svg" width="100%">
</picture>

The overall means include `printnum`, where the speed of each language's output library dominates. Over the 8 compute kernels alone, the geometric means relative to the fastest program are: NEX 1.22×, NEX (unchecked) 1.10×, C (clang) 1.20×, C (clang, checked) 1.35×, C (gcc) 1.00×, Rust 1.10×, Rust (checked) 1.22×, Go 1.28×, JavaScript (Node.js) 2.92×.

Measured on AMD Ryzen 7 5700X 8-Core Processor, Microsoft Windows [Version 10.0.26300.9818] (amd64, 16 logical CPUs), 2026-12-20. Median of 10 runs. Times are wall-clock milliseconds, including process start-up; in parentheses, time relative to the fastest program for that benchmark (1.00× = fastest; lower is better). **Checked** builds trap on integer overflow, as NEX does by default; **unchecked** NEX is built with `--overflow wrap`, which makes `+`, `-` and `*` wrap like C, Go and Rust release builds (division by zero and invalid shifts are still checked).

| Benchmark | NEX | NEX (unchecked) | C (clang) | C (clang, checked) | C (gcc) | Rust | Rust (checked) | Go | JavaScript (Node.js) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `collatz` | 596 (1.77×) | 384 (1.14×) | 383 (1.14×) | 596 (1.77×) | 337 (1.00×) | 385 (1.14×) | 592 (1.76×) | 577 (1.71×) | 6982 (20.74×) |
| `fib` | 438 (2.63×) | 289 (1.73×) | 288 (1.73×) | 486 (2.92×) | 166 (1.00×) | 289 (1.73×) | 439 (2.64×) | 518 (3.11×) | 1093 (6.56×) |
| `gcd` | 196 (1.02×) | 196 (1.02×) | 196 (1.02×) | 196 (1.02×) | 193 (1.00×) | 197 (1.02×) | 198 (1.03×) | 200 (1.03×) | 283 (1.47×) |
| `leibniz` | 510 (1.00×) | 511 (1.00×) | 510 (1.00×) | 510 (1.00×) | 511 (1.00×) | 511 (1.00×) | 511 (1.00×) | 515 (1.01×) | 621 (1.22×) |
| `mandelbrot` | 521 (1.01×) | 515 (1.00×) | 1012 (1.97×) | 1013 (1.97×) | 517 (1.00×) | 515 (1.00×) | 525 (1.02×) | 520 (1.01×) | 574 (1.11×) |
| `modhash` | 1068 (1.06×) | 1068 (1.06×) | 1067 (1.05×) | 1068 (1.06×) | 1012 (1.00×) | 1041 (1.03×) | 1040 (1.03×) | 1184 (1.17×) | 5005 (4.95×) |
| `primes` | 163 (1.00×) | 163 (1.00×) | 164 (1.01×) | 162 (1.00×) | 162 (1.00×) | 163 (1.01×) | 163 (1.00×) | 168 (1.04×) | 217 (1.34×) |
| `printnum` | 50.7 (1.03×) | 49.1 (1.00×) | 425 (8.65×) | 425 (8.65×) | 409 (8.32×) | 153 (3.11×) | 159 (3.24×) | 152 (3.11×) | 381 (7.76×) |
| `xorshift` | 914 (1.00×) | 914 (1.00×) | 914 (1.00×) | 914 (1.00×) | 915 (1.00×) | 915 (1.00×) | 915 (1.00×) | 943 (1.03×) | — |
| **Geometric mean vs fastest** | **1.20×** | **1.09×** | **1.49×** | **1.66×** | **1.27×** | **1.23×** | **1.36×** | **1.41×** | **3.30×** (8 of 9) |

Build time and executable size (median over the benchmarks):

| | Build time | Executable size |
|---|---:|---:|
| NEX | 306 ms | 165 KiB |
| NEX (unchecked) | 301 ms | 165 KiB |
| C (clang) | 244 ms | 140 KiB |
| C (clang, checked) | 242 ms | 140 KiB |
| C (gcc) | 304 ms | 60 KiB |
| Rust | 333 ms | 126 KiB |
| Rust (checked) | 239 ms | 127 KiB |
| Go | 822 ms | 2.3 MiB |

Benchmarks:

- `collatz` — Longest Collatz chain below 3 million: integer division and branches.
- `fib` — Recursive Fibonacci: function call overhead.
- `gcd` — Sum of gcd(i, j) for all 1 <= i, j <= 3000: tight loops with remainder.
- `leibniz` — Leibniz series for pi with 400 million terms: dependent float additions.
- `mandelbrot` — Mandelbrot set on a 1200x1200 grid, 500 iterations: floating point.
- `modhash` — 300 million steps of a polynomial hash modulo 1e9+7: checked multiply and add.
- `primes` — Count primes below 2 million by trial division: integer remainder.
- `printnum` — Print 3 million integers, one per line: integer formatting and buffered output.
- `xorshift` — 500 million steps of a xorshift64 generator: shifts and xor.

Toolchains: clang version 23.1.7 (https://github.com/llvm/llvm-project 6532c21545b74e8dbc62183785d397da73e2442e); gcc.exe (MinGW-W64 x86_64-ucrt-posix-seh, built by Brecht Sanders, r3) 16.2.0; go version go1.26.3 windows/amd64; nex 0.1.0 (language 0.1, edition 2026); Node.js v22.21.1; rustc 1.93.0 (254b59607 2026-01-19).

Method, caveats and per-run data: [benchmarks/README.md](benchmarks/README.md) and [benchmarks/results/latest.md](benchmarks/results/latest.md). Reproduce with `go run ./benchmarks/runner`.
<!-- BENCHMARKS:END -->

## Documentation

- [Documentation index](docs/index.md) — guides, language reference, compiler internals
- [SPECIFICATION.md](SPECIFICATION.md) — the language specification
- [ARCHITECTURE.md](ARCHITECTURE.md) — how the compiler is built
- [ROADMAP.md](ROADMAP.md) — milestones
- [ai/](ai/README.md) — material for AI agents: system prompt, quick reference, all compiler errors

Every NEX code block in the documentation is compiled by the test suite, and its output is checked when one is shown.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Security issues: [SECURITY.md](SECURITY.md).

## License

No license has been chosen yet. Until one is added, all rights are reserved by the author.
