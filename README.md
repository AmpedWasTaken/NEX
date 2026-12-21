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
### Runtime performance (ms)

Absolute wall-clock time per workload, including process startup. Lower is better. Each graph starts at zero and uses an independent scale.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/results/runtime-absolute-ms-dark.svg">
  <img alt="Runtime in milliseconds, lower is better. collatz; NEX: 596.1 ms; NEX (unchecked): 383.9 ms; C (clang): 383.2 ms; C (clang, checked): 595.9 ms; C (gcc): 336.7 ms; Rust: 384.8 ms; Rust (checked): 592.4 ms; Go: 576.8 ms; JavaScript (Node.js): 6982.1 ms. fib; NEX: 438.1 ms; NEX (unchecked): 288.8 ms; C (clang): 287.9 ms; C (clang, checked): 485.8 ms; C (gcc): 166.5 ms; Rust: 288.8 ms; Rust (checked): 438.8 ms; Go: 518.0 ms; JavaScript (Node.js): 1092.6 ms. gcd; NEX: 196.0 ms; NEX (unchecked): 195.9 ms; C (clang): 196.2 ms; C (clang, checked): 196.2 ms; C (gcc): 192.8 ms; Rust: 196.6 ms; Rust (checked): 197.7 ms; Go: 199.5 ms; JavaScript (Node.js): 282.9 ms. leibniz; NEX: 510.2 ms; NEX (unchecked): 510.8 ms; C (clang): 510.4 ms; C (clang, checked): 510.5 ms; C (gcc): 511.3 ms; Rust: 511.2 ms; Rust (checked): 510.9 ms; Go: 515.3 ms; JavaScript (Node.js): 621.1 ms. mandelbrot; NEX: 520.6 ms; NEX (unchecked): 515.2 ms; C (clang): 1012.0 ms; C (clang, checked): 1013.1 ms; C (gcc): 516.6 ms; Rust: 515.0 ms; Rust (checked): 525.0 ms; Go: 519.6 ms; JavaScript (Node.js): 574.1 ms. modhash; NEX: 1067.6 ms; NEX (unchecked): 1067.6 ms; C (clang): 1067.3 ms; C (clang, checked): 1067.5 ms; C (gcc): 1011.8 ms; Rust: 1041.0 ms; Rust (checked): 1040.4 ms; Go: 1184.5 ms; JavaScript (Node.js): 5005.4 ms. primes; NEX: 162.7 ms; NEX (unchecked): 162.6 ms; C (clang): 163.6 ms; C (clang, checked): 162.4 ms; C (gcc): 162.4 ms; Rust: 163.3 ms; Rust (checked): 162.9 ms; Go: 168.2 ms; JavaScript (Node.js): 217.1 ms. printnum; NEX: 50.7 ms; NEX (unchecked): 49.1 ms; C (clang): 424.6 ms; C (clang, checked): 424.8 ms; C (gcc): 408.7 ms; Rust: 152.6 ms; Rust (checked): 158.9 ms; Go: 152.5 ms; JavaScript (Node.js): 380.8 ms. xorshift; NEX: 914.0 ms; NEX (unchecked): 914.3 ms; C (clang): 914.2 ms; C (clang, checked): 913.8 ms; C (gcc): 914.6 ms; Rust: 914.7 ms; Rust (checked): 914.7 ms; Go: 942.6 ms; JavaScript (Node.js): not measured." src="benchmarks/results/runtime-absolute-ms-light.svg" width="100%">
</picture>

### Compilation time and executable size

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/results/build-time-and-binary-size-dark.svg">
  <img alt="Compilation time; NEX: 305.8 ms; NEX (unchecked): 300.9 ms; C (clang): 244.0 ms; C (clang, checked): 241.8 ms; C (gcc): 304.5 ms; Rust: 333.1 ms; Rust (checked): 238.8 ms; Go: 821.7 ms. Executable size; NEX: 165.0 KiB; NEX (unchecked): 165.0 KiB; C (clang): 140.5 KiB; C (clang, checked): 140.5 KiB; C (gcc): 59.9 KiB; Rust: 126.5 KiB; Rust (checked): 127.0 KiB; Go: 2405.5 KiB." src="benchmarks/results/build-time-and-binary-size-light.svg" width="100%">
</picture>

Measured on AMD Ryzen 7 5700X 8-Core Processor, Microsoft Windows [Version 10.0.26300.9818] (amd64, 16 logical CPUs), 2026-12-20. Median of 10 runs. Times are wall-clock milliseconds, including process start-up; lower is better. Each workload is reported separately; no aggregate runtime ranking is computed. **Checked** builds trap on integer overflow, as NEX does by default; **unchecked** NEX is built with `--overflow wrap`, which makes `+`, `-` and `*` wrap like C, Go and Rust release builds (division by zero and invalid shifts are still checked).

<details>
<summary>Full benchmark tables, toolchains and workload descriptions</summary>

| Benchmark | NEX | NEX (unchecked) | C (clang) | C (clang, checked) | C (gcc) | Rust | Rust (checked) | Go | JavaScript (Node.js) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `collatz` | 596.1 ms | 383.9 ms | 383.2 ms | 595.9 ms | 336.7 ms | 384.8 ms | 592.4 ms | 576.8 ms | 6982.1 ms |
| `fib` | 438.1 ms | 288.8 ms | 287.9 ms | 485.8 ms | 166.5 ms | 288.8 ms | 438.8 ms | 518.0 ms | 1092.6 ms |
| `gcd` | 196.0 ms | 195.9 ms | 196.2 ms | 196.2 ms | 192.8 ms | 196.6 ms | 197.7 ms | 199.5 ms | 282.9 ms |
| `leibniz` | 510.2 ms | 510.8 ms | 510.4 ms | 510.5 ms | 511.3 ms | 511.2 ms | 510.9 ms | 515.3 ms | 621.1 ms |
| `mandelbrot` | 520.6 ms | 515.2 ms | 1012.0 ms | 1013.1 ms | 516.6 ms | 515.0 ms | 525.0 ms | 519.6 ms | 574.1 ms |
| `modhash` | 1067.6 ms | 1067.6 ms | 1067.3 ms | 1067.5 ms | 1011.8 ms | 1041.0 ms | 1040.4 ms | 1184.5 ms | 5005.4 ms |
| `primes` | 162.7 ms | 162.6 ms | 163.6 ms | 162.4 ms | 162.4 ms | 163.3 ms | 162.9 ms | 168.2 ms | 217.1 ms |
| `printnum` | 50.7 ms | 49.1 ms | 424.6 ms | 424.8 ms | 408.7 ms | 152.6 ms | 158.9 ms | 152.5 ms | 380.8 ms |
| `xorshift` | 914.0 ms | 914.3 ms | 914.2 ms | 913.8 ms | 914.6 ms | 914.7 ms | 914.7 ms | 942.6 ms | — |


Build time and executable size (median over the benchmarks):

| | Build time | Executable size |
|---|---:|---:|
| NEX | 305.8 ms | 165 KiB |
| NEX (unchecked) | 300.9 ms | 165 KiB |
| C (clang) | 244.0 ms | 140 KiB |
| C (clang, checked) | 241.8 ms | 140 KiB |
| C (gcc) | 304.5 ms | 60 KiB |
| Rust | 333.1 ms | 126 KiB |
| Rust (checked) | 238.8 ms | 127 KiB |
| Go | 821.7 ms | 2.3 MiB |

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

</details>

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
