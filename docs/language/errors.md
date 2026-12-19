# Errors and panics

Language version: 0.1. Status: panics and `assert` implemented; `Result`, `Option` and `?` planned.

## Purpose

NEX separates **recoverable errors**, which are values a caller must handle, from **bugs**, which stop the program (panics).

## Syntax

```nex planned
panic("message")
assert(condition)
assert(condition, "message")

fn read_user(id: u64) -> Result<User, Error> {
    let user = database.get(id)?
    Ok(user)
}
```

## Semantics

- `panic(message)` prints `panic: message` and the source location (`file:line:column`) to standard error, flushes standard output, and exits with status 101. Panics do not unwind.
- The runtime panics on integer overflow, division by zero and out-of-range shifts.
- `assert(c)` panics with `assertion failed` when `c` is false.
- (Planned) `Result<T, E>` is `Ok(T)` or `Err(E)`. `expr?` returns `Err(e)` from the enclosing function; it is only allowed in functions that return `Result`. Ignoring a `Result` is a compile error.

## Valid examples

```nex
fn checked_div(a: i32, b: i32) -> i32 {
    assert(b != 0, "divisor must not be zero")
    a / b
}

fn main() {
    println(checked_div(10, 3))
}
```

```output
3
```

## Invalid examples

`panic` takes a `str` message:

```nex error=NEX-E-TYPE-001
fn main() {
    panic(42)
}
```

`Result` and `?` do not compile yet:

```nex unsupported
fn parse(s: str) -> Result<i32, Error> {
    Ok(1)
}
```

## Compiler behavior

`panic` has type `!`, so it can end a function of any result type. Panics carry the source position of the call or the failing operator.

## Error messages

Panic output is `panic: <message>` followed by `  at <file>:<line>:<column>`.

## Limitations

No `Result`/`Option`, no error types, no recovery from panics.

## Related features

[Types](types.md), [Enums](enums.md).

## Version compatibility

Panics introduced in 0.1.
