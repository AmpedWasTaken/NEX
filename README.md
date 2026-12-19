# NEX

NEX is an AI-native systems programming language: small, explicit and compiled to native code, with a compiler designed to be driven by people and by AI coding agents.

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

## Goals

- **Predictable for humans and AI:** one obvious way to write things, explicit types at function boundaries, no implicit conversions, no hidden control flow.
- **Safe by default:** integer overflow, division by zero and invalid shifts are checked in every build; memory safety through ownership and borrowing (designed in [memory-model.md](docs/specification/memory-model.md), not yet implemented).
- **Native performance:** compiled through LLVM, no garbage collector, no required runtime beyond a small C support library. (No performance claims are made until benchmarks exist.)
- **Tooling for agents:** every diagnostic has a stable code, a precise range, a fix suggestion and a JSON form; the compiler answers questions about programs (`nex symbols`, `nex type`, `nex explain`).

## Quick start

Requires Go 1.22+, and LLVM/clang 15+ for building executables.

```powershell
git clone https://github.com/AmpedWasTaken/NEX
cd NEX
go build -o nex.exe ./cmd/nex
./nex.exe run examples/hello.nex
```

Other commands: `nex check`, `nex build`, `nex explain`, `nex tokens`, `nex ast`, `nex ir`, `nex llvm`, `nex symbols`, `nex type`. See [docs/tooling/cli.md](docs/tooling/cli.md).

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
