# NEX 0.1 quick reference

Everything on this page compiles with compiler 0.1.0. Anything not on this page does not.

## Program

```nex
module demo                 // optional, must be first

/// Documentation comment.
pub fn main() {
    println("hi")
}
```

```output
hi
```

## Declarations and statements

```nex
const MAX: i64 = 1_000       // compile-time constant, any order

fn add(a: i64, b: i64) -> i64 {
    a + b                    // tail expression = return value
}

fn main() {
    let x = 5                // immutable, i32
    let mut y: i64 = 10      // mutable, explicit type
    y += add(x as i64, MAX)
    let x = "shadowed"       // new binding hides the old one
    println(x)
    println(y)
    if y > 100 { println("big") } else { println("small") }
}
```

```output
shadowed
1015
big
```

## Types

| Type | Literals |
|---|---|
| `bool` | `true`, `false` |
| `i8 i16 i32 i64 isize` | `-5`, `0x7f`, `0b1010`, `0o17`, `1_000`, `5i64` |
| `u8 u16 u32 u64 usize` | `255u8`, `0xFFFF_FFFFu32` |
| `f32 f64` | `1.5`, `2e10`, `0.5f32` |
| `char` | `'a'`, `'\n'`, `'\u{1F600}'` |
| `str` | `"text\twith escapes"` |
| `()` | (no value) |

Casts: between numeric types, `bool`/`char` → integer, `u8` → `char`. Float → integer saturates.

## Operators (high to low precedence)

| Operators | |
|---|---|
| `-x` `!x` | unary |
| `as` | cast |
| `* / %` `*%` | `*%`: wrapping multiply |
| `+ -` `+% -%` | `+% -%`: wrapping add/subtract |
| `<< >>` | |
| `&` | |
| `^` | |
| `\|` | |
| `== != < <= > >=` | non-associative |
| `&&` | |
| `\|\|` | |

## Control flow

```nex fragment
let mut n = 0
while n < 3 { n += 1 }
loop { n -= 1; if n == 0 { break } }
for i in 0..3 { print(i) }          // 0 1 2
for i in 1..=3 { print(i) }         // 1 2 3
let sign = if n < 0 { -1 } else if n == 0 { 0 } else { 1 }
println(sign)
```

## Built-ins

`print(v)`, `println(v)`, `println()`, `panic("message")`, `assert(cond)`, `assert(cond, "message")`.

## Errors

Diagnostics are `NEX-E-<AREA>-<NNN>` (errors) or `NEX-W-...` (warnings). `nex explain <code>` explains one. All codes: [COMPILER_ERRORS.md](COMPILER_ERRORS.md).

Fixed arrays: `let mut a: [i32; 3] = [1, 2, 3]`; `a[0] = 4`. Indexes are `usize`; out-of-range accesses panic in all modes. Arrays copy by value; no nested arrays or slicing yet.
