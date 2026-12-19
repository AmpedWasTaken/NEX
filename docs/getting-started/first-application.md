# A first application

This program prints the prime numbers below 50 and their count, using only features that work in 0.1.

```nex
/// Reports whether n is prime, by trial division.
fn is_prime(n: u32) -> bool {
    if n < 2 {
        return false
    }
    let mut d: u32 = 2
    while d * d <= n {
        if n % d == 0 {
            return false
        }
        d += 1
    }
    true
}

const LIMIT: u32 = 50

fn main() {
    let mut count = 0
    for n in 0..LIMIT {
        if is_prime(n) {
            print(n)
            print(" ")
            count += 1
        }
    }
    println()
    print("primes below ")
    print(LIMIT)
    print(": ")
    println(count)
}
```

```output
2 3 5 7 11 13 17 19 23 29 31 37 41 43 47 
primes below 50: 15
```

Things to notice:

- `d * d` is checked for overflow; if it overflowed, the program would stop with a panic rather than produce a wrong answer.
- `let mut d: u32 = 2` gives `d` the same type as `n`; without the annotation `d` would be `i32` and `d * d <= n` would be a type error (NEX-E-TYPE-004), because NEX never mixes integer types implicitly.
- `count` is inferred as `i32` from its literal.

Try introducing a mistake, such as removing `mut` from `count`, and run `nex check` to see the diagnostic and its suggested fix.
