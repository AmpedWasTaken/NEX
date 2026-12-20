# Variables

Language version: 0.1. Status: implemented.

## Purpose

`let` binds a name to a value. Bindings are immutable unless declared `mut`.

## Syntax

```nex planned
let name = value
let name: Type = value
let mut name = value
let _ = value
```

## Semantics

- The type is the declared type, or inferred from the value.
- An immutable binding cannot be assigned again. A `mut` binding can be assigned with `=` or a compound operator (`+=`, `-=`, `*=`, `/=`, `%=`, `&=`, `|=`, `^=`, `<<=`, `>>=`, and the wrapping `+%=`, `-%=`, `*%=`).
- Assignment is a statement, not an expression.
- A new `let` with the same name **shadows** the earlier binding from that point on.
- A binding is visible from its `let` to the end of the enclosing block.
- `let _ = value` evaluates `value` and discards it.

## Valid examples

```nex
fn main() {
    let name = "NEX"
    let mut count: i32 = 0
    count += 1
    count *= 10
    let count = count + 1
    println(name)
    println(count)
}
```

```output
NEX
11
```

## Invalid examples

```nex error=NEX-E-MUT-001
fn main() {
    let count = 0
    count += 1
}
```

```nex error=NEX-E-NAME-001
fn main() {
    {
        let inner = 1
    }
    println(inner)
}
```

## Compiler behavior

Unused variables produce warning NEX-W-NAME-001 (silence it with a leading `_`). A `mut` binding that is never assigned produces NEX-W-MUT-001.

## Error messages

NEX-E-MUT-001 (assignment to immutable binding), NEX-E-MUT-002 (assignment to a function or constant), NEX-E-NAME-001 (unknown name), NEX-E-TYPE-001 (value does not match the declared type).

## Limitations

- `let x: T` without a value is not supported yet (NEX-E-UNSUP-001).
- Destructuring (`let (a, b) = ...`) is planned.

```nex unsupported
fn main() {
    let x: i32
}
```

## Related features

[Types](types.md), [Constants](constants.md), [Ownership](ownership.md).

## Version compatibility

Introduced in 0.1.
