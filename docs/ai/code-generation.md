# Generating NEX code

Guidance for tools and models that write NEX 0.1 code.

1. **Use only implemented features.** The authoritative list is [STATUS.md](../../STATUS.md); the compact one is [ai/LANGUAGE_QUICK_REFERENCE.md](../../ai/LANGUAGE_QUICK_REFERENCE.md).
2. **Write explicit types** on every function parameter and result, and on `let` when a literal should not be `i32` or `f64`.
3. **Keep `{` on the same line** as `fn`, `if`, `else`, `while`, `for`, `loop`. Break long expressions after an operator, never before.
4. **Return with a tail expression** for the normal path and `return` for early exits.
5. **Check after every edit** with `nex check --json`, and fix by diagnostic code.

A typical, idiomatic 0.1 program:

```nex
/// Sums the digits of n.
fn digit_sum(mut n: u64) -> u64 {
    let mut sum = 0u64
    while n > 0 {
        sum += n % 10
        n /= 10
    }
    sum
}

fn main() {
    let value: u64 = 9876543210
    print("digit sum of ")
    print(value)
    print(" is ")
    println(digit_sum(value))
}
```

```output
digit sum of 9876543210 is 45
```
