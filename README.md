<p align="center">
  <img src="docs/assets/header.svg" alt="NEX — Written by AI, for AI." width="100%">
</p>

<h1 align="center">NEX</h1>
<p align="center">
  A small, explicit systems programming language built for AI agents and humans.<br>
  Compiles to native code through LLVM. Safe arithmetic by default.
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#use-nex-with-your-ai-agent">Use with AI</a> ·
  <a href="#language">Language</a> ·
  <a href="#benchmarks">Benchmarks</a> ·
  <a href="#documentation">Documentation</a>
</p>

> **Early prototype · NEX 0.1.0.** The compiler, scalar language core, fixed-size scalar arrays, native backend and MCP tools are implemented. The full systems language is still under development. See [STATUS.md](STATUS.md) for what works today.

## Why NEX?

NEX is a real compiled programming language, not a chatbot, AI runtime or scripting wrapper. Its syntax is intentionally small, its types are explicit, and its compiler exposes the information an agent needs to write and repair correct programs.

- **Predictable:** explicit function types, no implicit conversions, no macros or operator overloading.
- **Native:** Go compiler, LLVM backend and a small C runtime; no garbage collector.
- **Safe arithmetic:** integer overflow, division by zero and invalid shifts trap by default. Wrapping must be requested explicitly.
- **Machine-readable:** stable diagnostic codes, exact source ranges, JSON output and compiler-provided edits.

## Quick start

Install Go 1.22 or newer and LLVM/Clang 15 or newer. Windows native builds also require the MSVC linker and Windows SDK. The compiler and its analysis commands can run without Clang.

### Windows (PowerShell)

```powershell
git clone https://github.com/AmpedWasTaken/NEX.git
cd NEX
go build -o nex.exe ./cmd/nex
.\nex.exe version
.\nex.exe run examples/hello.nex
```

### Linux / macOS (shell)

```bash
git clone https://github.com/AmpedWasTaken/NEX.git
cd NEX
go build -o nex ./cmd/nex
./nex version
./nex run examples/hello.nex
```

Native execution has been verified on Linux x86-64 (including fixed arrays); the earlier scalar-only suite was verified on Windows x86-64. macOS remains a portability target. Set `NEX_CLANG` to the full Clang executable path if it is not detected.

Add the directory containing the built executable to your PATH to use `nex` from any project, or use its absolute path.

## Use NEX with your AI agent

The compiler is the source of truth. Give your coding agent the language reference and let it query the compiler instead of guessing language features.

### 1. Connect the compiler over MCP

NEX includes a local stdio MCP server. No additional MCP package or API key is required. After building the executable, register it in your MCP client's configuration:

```json
{
  "mcpServers": {
    "nex": {
      "command": "/absolute/path/to/nex",
      "args": ["mcp"]
    }
  }
}
```

On Windows use an absolute path such as `C:/tools/NEX/nex.exe`. For Claude Code, the equivalent registration command is:

```bash
claude mcp add nex -- /absolute/path/to/nex mcp
```

See the [MCP setup guide](ai/MCP_SETUP.md) for client configuration and tool details.

The MCP server exposes nine compiler tools. In particular:

| Tool | Purpose |
|---|---|
| `nex_reference` | Read the language rules before generating code. |
| `nex_check` | Get structured diagnostics and suggested edits. |
| `nex_fix` | Preview or apply compiler-suggested repairs. |
| `nex_format` | Produce canonical source formatting. |
| `nex_run` | Compile and execute a program; inspect its output and status. |
| `nex_explain` | Understand a diagnostic and its correction. |
| `nex_symbols`, `nex_type_at`, `nex_inspect` | Query signatures, types and compiler representations. |

Run the server locally and grant only the access your project requires. `nex_run` executes native code on the host; it is not a security sandbox.

### 2. Give the agent a task

Copy this prompt into your coding agent and point it to your checkout:

```text
Write this project in NEX 0.1 using the local NEX compiler.
Start by calling nex_reference, or read ai/LANGUAGE_QUICK_REFERENCE.md
and ai/NEX_SYSTEM_PROMPT.md in the NEX repository.

Use only implemented language features. Check STATUS.md when unsure.
Run nex_check, review diagnostics and apply safe fixes with nex_fix.
Format the code, then run it and verify the actual output.
Use nex_explain for any unfamiliar diagnostic.
Do not claim a program works unless it has been checked and tested.
If a required feature is unavailable, explain the limitation.
```

### 3. Use the same workflow without MCP

```bash
nex context .
nex check --json main.nex
nex fix --dry-run main.nex
nex fix main.nex
nex fmt main.nex
nex run main.nex
nex build --release main.nex
```

The standard fix command applies only fixes marked safe; review the preview before applying edits. The optional `--all` flag includes fixes that may reflect inferred intent.

**Agent resources:** [system prompt](ai/NEX_SYSTEM_PROMPT.md) · [quick reference](ai/LANGUAGE_QUICK_REFERENCE.md) · [generation guide](ai/CODE_GENERATION_GUIDE.md) · [diagnostic catalogue](ai/COMPILER_ERRORS.md) · [MCP reference](docs/ai/mcp-server.md).

## Language

Save this program as `main.nex`:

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

### Language status

| Available in 0.1 | Planned, not available |
|---|---|
| Functions, explicit scalar types and constants | Structs, enums, nested arrays and slices |
| Fixed-size scalar arrays, checked indexes | Array borrowing and heap-backed collections |
| Immutable and mutable bindings | Ownership, borrowing and heap types |
| Loops, ranges and conditional expressions | Generics, traits and pattern matching |
| Arithmetic checks and explicit wrapping | Multi-file modules and package management |
| Native executables and compiler tooling | Standard library, concurrency and LSP |

Unsupported syntax is rejected rather than silently accepted. [Full implementation status](STATUS.md) · [language specification](SPECIFICATION.md).

## Benchmarks

NEX is compared against C (Clang and GCC), Rust, Go and JavaScript with equivalent workloads and verified output. All execution and build times are absolute milliseconds, with no relative multiplier ranking. The published results were collected before fixed-array support; they do not measure array performance.

<!-- BENCHMARKS:START -->
<picture>
  <source media="(prefers-color-scheme: dark)" srcset="benchmarks/results/nex-performance-matrix-dark.svg">
  <img alt="NEX benchmark results: runtime and compilation time in milliseconds, executable size in KiB. Full accessible tables and measurements are linked below." src="benchmarks/results/nex-performance-matrix-light.svg" width="100%">
</picture>

**Test environment:** AMD Ryzen 7 5700X 8-Core Processor, Microsoft Windows [Version 10.0.26300.9818] (amd64, 16 logical CPUs), 2026-12-20. Median of 10 runs. Each workload has an independent zero-based scale. Runtime includes process startup. Checked arithmetic traps on overflow; wrapping opts out of overflow checks for addition, subtraction, multiplication and negation (division and shift checks remain).

These microbenchmarks cover scalar computation and integer output, not heap allocation, real-world applications or concurrency. Compiler and runtime performance on other hardware may differ.

[Full results and toolchains](benchmarks/results/latest.md) · [Raw measurements](benchmarks/results/latest.json) · [Methodology and caveats](benchmarks/README.md)

Reproduce with `go run ./benchmarks/runner`. Redraw from existing data with `go run ./benchmarks/runner -charts`.
<!-- BENCHMARKS:END -->

## Documentation

| Start here | Reference |
|---|---|
| [Documentation index](docs/index.md) | [Language specification](SPECIFICATION.md) |
| [Installation guide](docs/getting-started/installation.md) | [CLI commands](docs/tooling/cli.md) |
| [AI agent bundle](ai/README.md) | [MCP protocol and tools](docs/ai/mcp-server.md) |
| [Examples](examples/) | [Compiler architecture](ARCHITECTURE.md) |
| [Current status](STATUS.md) | [Development roadmap](ROADMAP.md) |

## Contributing

NEX is written by AI, directed and reviewed by its human maintainer. The project aims to make every claim verifiable: documentation examples are checked by the test suite, compiler diagnostics have stable codes, and benchmarks validate output before measuring time.

Run the compiler and tooling tests with `go test ./...`. See [CONTRIBUTING.md](CONTRIBUTING.md) and [SECURITY.md](SECURITY.md).

## License

No license has been chosen yet. All rights are reserved by the author; do not assume public repository access grants permission to redistribute or use the code beyond applicable law and GitHub's terms.
