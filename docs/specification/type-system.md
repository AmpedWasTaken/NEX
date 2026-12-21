# NEX type system

Language version: 0.1. Status: **normative** for the parts marked *implemented*; the rest is a design that later versions will refine.

This page defines the types of NEX and the rules the compiler checks. The implementation is `compiler/types` and `compiler/semantic`. Each rule names the diagnostic emitted when it is broken.

## 1. Principles

1. **No implicit conversions.** A value of one type is never silently used as another type. Numeric conversions are written with `as` (NEX-E-TYPE-001, NEX-E-TYPE-004).
2. **No null.** No type has a null or "zero" value that you did not write. Absence will be expressed with `Option<T>` (planned).
3. **Errors are values.** Recoverable errors will be `Result<T, E>` values, propagated with `?` (planned). Unrecoverable errors are panics.
4. **Local inference only.** Function signatures are always written out. Inside a function body the types of `let` bindings and literals are inferred from their initializers and context. Inference never crosses function boundaries, so every function can be understood from its signature.
5. **Checked by NEX, not by LLVM.** Every rule here is enforced by the NEX checker before code generation.

## 2. Types in v0.1 (implemented)

| Type | Values | Size |
|---|---|---|
| `bool` | `true`, `false` | 1 byte |
| `i8` `i16` `i32` `i64` | two's complement signed integers | 1, 2, 4, 8 bytes |
| `u8` `u16` `u32` `u64` | unsigned integers | 1, 2, 4, 8 bytes |
| `isize` `usize` | pointer-sized integers (64-bit on all supported targets) | 8 bytes |
| `f32` `f64` | IEEE 754 binary32 and binary64 | 4, 8 bytes |
| `char` | a Unicode scalar value (U+0000..U+D7FF, U+E000..U+10FFFF) | 4 bytes |
| `str` | an immutable UTF-8 string slice: pointer and length | 16 bytes |
| `()` | the unit type; its only value is `()` | 0 bytes |
| `!` | the never type: expressions that do not produce a value (`return`, `break`, `continue`, `panic(...)`, `loop` without `break`) | 0 bytes |

`!` cannot be written in source in v0.1; it appears in diagnostics. An expression of type `!` can be used where any type is expected.

In v0.1 every value of these types is **copied** on assignment and when passed to a function. Ownership (move semantics) matters only for types that own resources, which arrive with structs and the standard library; see [memory-model.md](memory-model.md).

## 3. Literals

| Literal | Type |
|---|---|
| `42`, `0xFF`, `0o17`, `0b1010`, `1_000` | the integer type the context expects; `i32` if none |
| `42u8`, `7_i64` (suffix) | the suffix type |
| `1.5`, `2e10` | the float type the context expects; `f64` if none |
| `1.5f32` | `f32` |
| `'a'`, `'\n'`, `'\u{1F600}'` | `char` |
| `"text"` | `str` |
| `true`, `false` | `bool` |

"The context expects" means: the declared type of a `let`, the parameter type of a call argument, the declared result type of a function for its tail and `return` values, the other operand of a binary operator, and the target of an assignment. An integer literal in a float context is a float (`let x: f64 = 1`), but a float literal in an integer context is an error.

A literal must fit its type (NEX-E-TYPE-006). A negative literal is checked as one value, so `-128i8` is valid while `128i8` is not.

```nex error=NEX-E-TYPE-006
fn main() {
    let big = 3000000000
}
```

Integer literals default to `i32` even when that does not fit; write `3_000_000_000i64` or give the variable a type.

## 4. Operators

Both operands of a binary operator must have the **same type** (NEX-E-TYPE-004). The result type is:

| Operators | Operand types | Result |
|---|---|---|
| `+` `-` `*` `/` `%` | any integer or float type | the operand type |
| `+%` `-%` `*%` (wrapping) | any integer type | the operand type |
| `&` `\|` `^` | any integer type, or `bool` | the operand type |
| `<<` `>>` | any integer type (the shift amount has the same type) | the operand type |
| `&&` `\|\|` | `bool` (short-circuit) | `bool` |
| `==` `!=` | integers, floats, `bool`, `char`, `str` | `bool` |
| `<` `<=` `>` `>=` | integers, floats, `char` | `bool` |
| unary `-` | signed integers and floats | the operand type |
| unary `!` | `bool` (logical not), integers (bitwise not) | the operand type |

`str` comparison compares bytes; there is no ordering on `str` yet.

### 4.1 Integer arithmetic is checked

Integer arithmetic never silently wraps. In **every** build mode (debug and release), unless the program is built with `--overflow wrap` (§4.1.1):

- `+`, `-`, `*` and unary `-` **panic** with `arithmetic overflow` if the mathematical result does not fit the type.
- `/` and `%` **panic** with `division by zero` when the divisor is zero, and with `arithmetic overflow` for `MIN / -1` and `MIN % -1` on signed types.
- `/` truncates toward zero; `%` has the sign of the dividend (`-7 % 3 == -1`).
- `<<` and `>>` **panic** with `shift amount out of range` when the shift amount is at least the bit width (or negative). `>>` is arithmetic for signed types and logical for unsigned types. Bits shifted out of `<<` are discarded.

Saturating and checked-returning-`Option` arithmetic will be methods in the standard library. See [ADR 0004](../decisions/0004-integer-overflow-traps.md).

#### 4.1.1 Wrapping arithmetic

`+%`, `-%` and `*%` compute the mathematical result modulo 2^N, where N is the bit width (two's complement for signed types), and never panic. They have the precedence of `+`, `-` and `*`, apply to integer types only (NEX-E-TYPE-004 otherwise), and have compound forms `+%=`, `-%=` and `*%=`. In constants they wrap as well.

A program built with `--overflow wrap` (`nex build`, `nex run`, `nex llvm`) treats every integer `+`, `-`, `*` and unary `-` as wrapping. `/`, `%` and shifts keep their checks, and overflow detected during constant evaluation remains a compile error. See [ADR 0012](../decisions/0012-opt-in-wrapping-arithmetic.md).

### 4.2 Float arithmetic

`f32` and `f64` follow IEEE 754 with round-to-nearest-even. Division by zero produces an infinity or NaN; it does not panic. `==` on NaN is `false` and `!=` on NaN is `true`.

### 4.3 Constant folding

Operations whose operands are all compile-time constants are evaluated by the compiler with exactly the runtime rules above. A fold that would panic at run time is a compile-time error instead (NEX-E-CONST-002):

```nex error=NEX-E-CONST-002
fn main() {
    let x = 10 / 0
}
```

Known limitation: compile-time float constants cannot represent negative zero, so a folded expression such as `0.0 * -1.0` yields `0` rather than `-0`. The literal `-0.0` itself is preserved.

## 5. Casts (`as`)

`x as T` is allowed for:

| From | To | Semantics |
|---|---|---|
| integer | integer | truncate to the target width, or sign-extend (signed source) / zero-extend (unsigned source) |
| integer | float | nearest representable value |
| float | integer | truncate toward zero, then **saturate** to the target range; NaN becomes 0 |
| float | float | nearest representable value |
| `bool` | integer | `false` is 0, `true` is 1 |
| `char` | integer | the scalar value, then as integer-to-integer |
| `u8` | `char` | the code point U+0000..U+00FF |

Casts never panic. Anything else is NEX-E-TYPE-007; for example there is no cast between `str` and numbers, and only `u8` converts to `char` (other integers may not be scalar values).

```nex
fn main() {
    println(300 as u8)
    println(-1 as u32)
    println(3.99 as i32)
    println(1e10 as i32)
    println('A' as u32)
    println(97u8 as char)
}
```

```output
44
4294967295
3
2147483647
65
a
```

## 6. Bindings and mutability

- `let name = value` creates an immutable binding. `let mut name = value` creates a mutable one. Assigning to an immutable binding is NEX-E-MUT-001.
- Parameters are immutable unless declared `mut name: T`.
- A `let` may shadow an earlier binding of the same name; the earlier binding still exists but is no longer reachable by name.
- `let _ = value` evaluates and discards a value.
- Functions and constants cannot be assigned (NEX-E-MUT-002).
- `let` without an initializer is not supported in v0.1.

## 7. Blocks and expressions

Blocks, `if`, `while`, `loop` and `for` are expressions.

- A block's value is its **tail**: a final expression statement without `;`. A block without a tail has type `()`, or `!` if a statement in it never completes.
- `if c { a } else { b }`: `c` must be `bool`; both branches must have the same type, which is the type of the `if`. Without `else`, the type is `()`.
- `while` and `for` have type `()`. `loop` has type `()` if it contains a `break` for that loop, otherwise `!`.
- `for x in a..b` iterates `a, a+1, ..., b-1`; `a..=b` includes `b`. Both bounds are evaluated once and must be integers of the same type. The loop never increments past `b`, so `for i in 0u8..=255u8` terminates without overflow. In v0.1 `for` iterates only over integer ranges.

### 7.1 Discarded values

An expression statement's value is discarded. To catch mistakes such as `x + 1` instead of `x += 1` or `x == 1` instead of `x = 1`, discarding a value other than `()` is an error (NEX-E-TYPE-005), **except** for function calls, whose results may be ignored. (When `Result` arrives, ignoring a `Result` will be an error.)

The same rule applies to the tail of a block whose value is not used, such as a function body returning `()`.

## 8. Functions

```nex
fn add(a: i32, b: i32) -> i32 {
    a + b
}

fn log(message: str) {
    println(message)
}

fn main() {
    log("sum:")
    println(add(2, 3))
}
```

```output
sum:
5
```

- The result type defaults to `()` when `->` is omitted.
- The body's tail value, or a `return` value, must have the result type. A body that ends without a value in a function with a non-`()` result is NEX-E-TYPE-001.
- Calls must pass exactly one argument per parameter (NEX-E-TYPE-002), each assignable to the parameter type.
- Functions can be called before they are declared, and may be recursive or mutually recursive.
- Functions are not values in v0.1: a function name may only be called.
- `main` takes no parameters and returns `()` (NEX-E-TYPE-008). An executable needs `main` (NEX-E-NAME-004).

## 9. Constants

`const NAME[: T] = expr` declares a compile-time constant. The initializer may use literals, other constants (in any order, but not cyclically: NEX-E-CONST-003), operators and casts. Calls and control flow are not allowed (NEX-E-CONST-001). Constants may have type `bool`, `char`, `str`, or any numeric type. Without an annotation the type is inferred like a `let`.

## 10. Built-in functions (v0.1)

These are compiler intrinsics until the standard library and traits exist:

| Function | Meaning |
|---|---|
| `print(value)` | writes `value` to standard output |
| `println(value)` / `println()` | writes `value` (if any) and `\n` |
| `panic(message: str) -> !` | prints `panic: <message>` and the source location to standard error and exits with status 101 |
| `assert(condition: bool)` / `assert(condition, message: str)` | panics with `assertion failed` (or the message) when the condition is false |

Printable types are `str`, `bool`, `char`, integers and floats (NEX-E-TYPE-009). Floats print in the shortest form that reads back as the same value: `1.0` prints `1`, `0.1 + 0.2` prints `0.30000000000000004`, `1e20` prints `1e20`; NaN prints `NaN` and infinities print `inf` and `-inf`.

## 10.1 Fixed-size arrays

- A fixed array has type `[T; N]`, where `T` is a scalar (`bool`, numeric, `char`, or `str`) and `N` is a compile-time expression of type `usize` between 0 and 65536 inclusive. Arrays with different element types or lengths are different types.
- Literals `[a, b, c]` take their element type from an expected array type, or the first element producing a value. Every element must have that type; no implicit conversions occur. An empty literal requires an expected array type. Literal expressions are evaluated left to right.
- Arrays are values. Assignment, initialization, argument passing and return copy the entire array. There is no aliasing through array copies.
- `array[index]` requires an index of type `usize`. The index is evaluated once. An out-of-range index panics with `index out of bounds` (exit 101), including in wrapping mode. An in-range constant index needs no runtime bounds check.
- Element assignment and compound assignment require a mutable array variable (or mutable parameter). The index expression is evaluated before the right-hand side. On variable access the indexed location refers to the current storage of that variable. Index checks are performed before memory access.
- Array comparison, array constants, nested arrays, slices, array iteration, generic elements and heap-backed arrays are not implemented. Arrays occupy local or parameter storage; large arrays may exhaust the stack.

## 11. Planned type-system features

The following are designed but **not implemented**; using them is NEX-E-UNSUP-001.

- **Structs** (`type User = { id: u64, name: String }`): nominal product types with named fields. Field access `u.name`, literals `User { id: 1, name: n }`.
- **Enums** with payloads, and exhaustive `match`: every `match` must cover all variants; a missing variant is a compile error naming it.
- **`Option<T>` and `Result<T, E>`** as ordinary generic enums in the prelude; `?` returns early with the `Err`/`None`.
- **Generics** with trait bounds, compiled by monomorphization (static dispatch).
- **Traits**: interfaces implemented explicitly with `impl Trait for Type`. Dynamic dispatch only through an explicit trait-object type.
- **References** `&T` and `&mut T`, governed by the ownership rules in [memory-model.md](memory-model.md).
- **Tuples, nested arrays and slices `[T]`**, with bounds-checked indexing (a panic when the index is out of range, unless the compiler proves it in range).
- **Modules and `use`**: one module per directory; `pub` controls visibility across modules.
