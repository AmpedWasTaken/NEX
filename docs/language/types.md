# Types

Language version: 0.1. Status: scalar types and fixed-size scalar arrays implemented. Full rules: [type-system.md](../specification/type-system.md).

## Purpose

Every value has a type known at compile time. NEX never converts between types implicitly.

## Syntax

`bool`, `i8`, `i16`, `i32`, `i64`, `isize`, `u8`, `u16`, `u32`, `u64`, `usize`, `f32`, `f64`, `char`, `str`, and the unit type `()`.

## Semantics

- Integer literals take their type from context, default `i32`; float literals default to `f64`. A suffix fixes the type: `255u8`, `1.5f32`.
- Arithmetic requires both operands to have the same type. Convert with `as`.
- Integer overflow, division by zero and oversized shifts panic at run time in every build mode.
- The wrapping operators `+%`, `-%` and `*%` wrap around instead of panicking, for hashes, random number generators and checksums. Building with `--overflow wrap` makes all integer `+`, `-` and `*` wrap (see [type-system.md §4.1.1](../specification/type-system.md)).
- `char` is a Unicode scalar value; `str` is an immutable UTF-8 string.

## Valid examples

```nex
fn main() {
    let small: u8 = 200
    let wide = small as i64 * 1000
    let ratio = 3.0 / 4.0
    let letter = 'λ'
    let ok = wide > 100 && ratio < 1.0
    println(wide)
    println(ratio)
    println(letter)
    println(ok)
}
```

```output
200000
0.75
λ
true
```

Wrapping arithmetic, here an FNV-1a hash of three bytes:

```nex
fn main() {
    let mut h: u64 = 14695981039346656037
    for b in 97..100u64 {
        h = (h ^ b) *% 1099511628211
    }
    println(h)
    let x: u8 = 250
    println(x +% 10)
}
```

```output
16654208175385433931
4
```

## Invalid examples

Mixing integer types:

```nex error=NEX-E-TYPE-004
fn main() {
    let a: i32 = 1
    let b: i64 = 2
    println(a + b)
}
```

A literal that does not fit:

```nex error=NEX-E-TYPE-006
fn main() {
    let b: u8 = 256
}
```

## Compiler behavior

Types are checked by the NEX checker. Constant expressions are folded at compile time with the same rules as run time.

## Error messages

NEX-E-TYPE-001 (mismatched types), NEX-E-TYPE-004 (invalid operands), NEX-E-TYPE-006 (literal out of range), NEX-E-TYPE-007 (invalid cast), NEX-E-NAME-003 (unknown type, with suggestions such as `int` → `i32`).

## Limitations

Fixed-size arrays of scalar types are copied by value; indexes have type `usize` and always trap when out of bounds. Array sizes are compile-time `usize` values between 0 and 65536. Nested arrays, slices, structs, enums, tuples, references, `String` and generic types are not yet supported.

```nex
fn first(values: [i32; 3]) -> i32 {
    values[0]
}
```

## Related features

[Variables](variables.md), [Structs](structs.md), [Enums](enums.md).

## Version compatibility

Introduced in 0.1.
