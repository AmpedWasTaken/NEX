# Code generation guide

How an agent should produce working NEX 0.1 code. The longer version is [docs/ai/agent-guide.md](../docs/ai/agent-guide.md).

## Loop

```
write code → nex fix → nex check --brief (or --json) → fix by code → repeat → nex fmt → nex run
```

Stop when `"success": true` and `diagnostics` is empty.

## Translating common patterns

| You want | Write in NEX 0.1 |
|---|---|
| a struct | separate variables or parameters |
| `match` on an integer | `if`/`else if` chain |
| a fixed-size scalar array | `let a: [i32; 3] = [1, 2, 3]`; use `usize` indexes |
| a dynamically sized list | not possible yet; compute values in a loop |
| returning an error | return a `bool` or sentinel, or `panic` for bugs |
| string formatting | several `print` calls followed by `println` |
| reading input | not possible yet |

## Example: FizzBuzz

```nex
fn main() {
    for i in 1..=15 {
        if i % 15 == 0 {
            println("FizzBuzz")
        } else if i % 3 == 0 {
            println("Fizz")
        } else if i % 5 == 0 {
            println("Buzz")
        } else {
            println(i)
        }
    }
}
```

```output
1
2
Fizz
4
Buzz
Fizz
7
8
Fizz
Buzz
11
Fizz
13
14
FizzBuzz
```

## Repair examples

| Diagnostic | Typical cause | Fix |
|---|---|---|
| NEX-E-TYPE-004 `cannot apply + to i32 and i64` | mixed integer types | cast one side with `as` |
| NEX-E-TYPE-006 literal out of range | e.g. `3000000000` as `i32` | annotate `: i64` or `: u32` |
| NEX-E-TYPE-001 missing result | last line ends with `;` or is a statement | make the value the last expression |
| NEX-E-UNSUP-001 | a planned feature | rewrite without it |
