# Constants

Language version: 0.1. Status: implemented.

## Purpose

`const` names a value computed at compile time.

## Syntax

```nex planned
[pub] const NAME = expression
[pub] const NAME: Type = expression
```

## Semantics

- The initializer is evaluated by the compiler. It may use literals, other constants (declared anywhere in the file), arithmetic, comparison, logical and bitwise operators, and `as` casts.
- Evaluation uses the run-time rules, so overflow or division by zero is a compile error.
- Constants may be `bool`, `char`, `str` or numeric. A use of a constant is replaced by its value.

## Valid examples

```nex
const BUFFER_SIZE = 4096
const HALF: i64 = BUFFER_SIZE as i64 / 2
const GREETING = "hi"
const VERBOSE = BUFFER_SIZE > 1024

fn main() {
    println(HALF)
    println(GREETING)
    println(VERBOSE)
}
```

```output
2048
hi
true
```

## Invalid examples

```nex error=NEX-E-CONST-002
const BYTE: u8 = 255 + 1
```

```nex error=NEX-E-CONST-003
const A: i32 = B
const B: i32 = A
```

## Compiler behavior

Constants are evaluated once, in dependency order, before function bodies are checked.

## Error messages

NEX-E-CONST-001 (not constant), NEX-E-CONST-002 (overflow, division by zero), NEX-E-CONST-003 (cycle), NEX-E-MUT-002 (assigning to a constant).

## Limitations

Compile-time function calls (`const fn`) are planned. Compile-time floats cannot represent `-0.0`.

## Related features

[Variables](variables.md), [Types](types.md).

## Version compatibility

Introduced in 0.1.
