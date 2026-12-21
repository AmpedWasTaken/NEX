# NEX language overview

Language version: 0.1.

NEX is a compiled systems language for human developers and AI coding agents. It aims to combine Go's simplicity, Rust's memory safety, and C/Zig-level control, with a small grammar and machine-readable tooling.

**What works today (v0.1):** functions, `let`/`let mut` bindings, the scalar types (`bool`, integers, floats, `char`, `str`), fixed-size scalar arrays, arithmetic with overflow checking, `if`/`while`/`loop`/`for` over integer ranges, constants with compile-time evaluation, and the built-ins `print`, `println`, `panic` and `assert`. Programs compile to native executables through LLVM.

**Designed but not implemented:** structs, enums, `match`, generics, traits, `Result`/`Option`, references and the ownership checker, modules, the standard library, concurrency. The parser accepts their syntax; the compiler rejects them with NEX-E-UNSUP-001. See [STATUS.md](../../STATUS.md).

```nex
/// Returns the n-th Fibonacci number.
fn fib(n: i64) -> i64 {
    if n < 2 {
        return n
    }
    fib(n - 1) + fib(n - 2)
}

fn main() {
    for i in 0i64..10 {
        print(fib(i))
        print(" ")
    }
    println()
}
```

```output
0 1 1 2 3 5 8 13 21 34 
```

## Pages

| Page | Status |
|---|---|
| [Syntax](syntax.md) | implemented |
| [Variables](variables.md) | implemented |
| [Types](types.md) | implemented (scalar types and fixed-size scalar arrays) |
| [Functions](functions.md) | implemented |
| [Control flow](control-flow.md) | implemented |
| [Constants](constants.md) | implemented |
| [Errors and panics](errors.md) | panics implemented; `Result` planned |
| [Structs](structs.md), [Enums](enums.md), [Generics](generics.md), [Traits](traits.md) | planned |
| [Ownership](ownership.md), [Borrowing](borrowing.md), [Lifetimes](lifetimes.md), [Memory](memory.md) | design |
| [Modules](modules.md) | `module` parsed; `use` planned |
| [Concurrency](concurrency.md) | design draft |
