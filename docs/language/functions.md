# Functions

Language version: 0.1. Status: implemented (no generics or methods yet).

## Purpose

Functions are the unit of code. Every function signature is written out in full, so a function can be understood without reading its body.

## Syntax

```nex planned
[pub] fn name(param: Type, mut other: Type) -> Result {
    body
}
```

## Semantics

- Parameters are passed by value (copied, for the types available in v0.1). A parameter declared `mut` can be assigned inside the function.
- The result type defaults to `()`.
- The value of the body's final expression (its *tail*, with no `;`) is returned. `return value` returns early.
- Functions may be declared in any order and may call themselves.
- `pub` marks a function as part of the module's public API (meaningful once modules exist).
- `///` comments document the function; `nex symbols` reports them.

## Valid examples

```nex
/// Greatest common divisor.
fn gcd(mut a: u64, mut b: u64) -> u64 {
    while b != 0 {
        let t = b
        b = a % b
        a = t
    }
    a
}

fn sign(x: i32) -> i32 {
    if x < 0 {
        return -1
    }
    if x == 0 { 0 } else { 1 }
}

fn main() {
    println(gcd(48, 18))
    println(sign(-5))
}
```

```output
6
-1
```

## Invalid examples

Missing result value:

```nex error=NEX-E-TYPE-001
fn answer() -> i32 {
    let x = 42
}
```

Wrong number of arguments:

```nex error=NEX-E-TYPE-002
fn add(a: i32, b: i32) -> i32 {
    a + b
}

fn main() {
    println(add(1))
}
```

A tail value in a function that returns nothing:

```nex error=NEX-E-TYPE-005
fn five() {
    5
}
```

## Compiler behavior

Each function becomes one NEX IR function and one LLVM function. `main` is the program's entry point; it takes no parameters and returns nothing.

## Error messages

NEX-E-TYPE-001, NEX-E-TYPE-002, NEX-E-TYPE-003 (calling a non-function), NEX-E-TYPE-005, NEX-E-TYPE-008 (bad `main`), NEX-E-NAME-002 (duplicate function or parameter), NEX-E-NAME-004 (no `main` when building), NEX-E-NAME-005 (redefining a built-in).

## Limitations

Generic functions, methods, closures and function values are planned:

```nex unsupported
fn identity<T>(value: T) -> T {
    value
}
```

## Related features

[Control flow](control-flow.md), [Generics](generics.md), [Traits](traits.md).

## Version compatibility

Introduced in 0.1.
