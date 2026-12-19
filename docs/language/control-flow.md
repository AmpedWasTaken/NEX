# Control flow

Language version: 0.1. Status: `if`, `while`, `loop`, `for` over integer ranges, `break`, `continue`, `return` implemented. `match` planned.

## Purpose

Conditional and repeated execution. `if` and blocks are expressions, so they produce values.

## Syntax

```nex planned
if condition { ... } else if other { ... } else { ... }
while condition { ... }
loop { ... }
for i in start..end { ... }
for i in start..=last { ... }
break
continue
return value
```

## Semantics

- Conditions must be `bool`; there is no truthiness.
- `if`/`else` produces the value of the branch taken; both branches must have the same type.
- `for i in a..b` runs with `i = a, a+1, ..., b-1`; `a..=b` includes `b`. Bounds are evaluated once. The variable `i` is immutable. Iterating up to a type's maximum value is safe.
- `break` leaves the innermost loop; `continue` starts its next iteration.
- `loop` repeats until `break` or `return`.

## Valid examples

```nex
fn collatz_steps(start: u64) -> u32 {
    let mut n = start
    let mut steps: u32 = 0
    while n != 1 {
        n = if n % 2 == 0 { n / 2 } else { 3 * n + 1 }
        steps += 1
    }
    steps
}

fn main() {
    println(collatz_steps(27))
    let mut found = 0
    for i in 1..=100 {
        if i % 7 != 0 {
            continue
        }
        found += 1
        if found == 3 {
            println(i)
            break
        }
    }
    let mut x = 0
    loop {
        x += 5
        if x > 12 {
            break
        }
    }
    println(x)
}
```

```output
111
21
15
```

## Invalid examples

```nex error=NEX-E-TYPE-001
fn main() {
    let n = 3
    if n {
        println(n)
    }
}
```

```nex error=NEX-E-CTRL-001
fn main() {
    break
}
```

## Compiler behavior

Control flow lowers to basic blocks in NEX IR. Code after `return`, `break`, `continue` or `panic` is unreachable and generates no instructions.

## Error messages

NEX-E-TYPE-001 (non-`bool` condition, branch type mismatch), NEX-E-CTRL-001 (`break`/`continue` outside a loop), NEX-E-TYPE-005 (an `if` whose value is discarded).

## Limitations

`match`, `break` with a value, labeled loops and `for` over collections are planned:

```nex unsupported
fn describe(n: i32) -> str {
    match n {
        0 => "zero"
        _ => "other"
    }
}
```

## Related features

[Functions](functions.md), [Enums](enums.md).

## Version compatibility

Introduced in 0.1.
