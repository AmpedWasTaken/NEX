# Standard library

Status: **not implemented.** NEX 0.1 has no standard library and no `use` statement. Four built-in functions are available in every program:

| Built-in | Signature | Behavior |
|---|---|---|
| `print` | `print(value)` | writes `value` to standard output; `value` is `bool`, any integer, `f32`, `f64`, `char` or `str` |
| `println` | `println()` or `println(value)` | like `print`, then writes `\n` |
| `panic` | `panic(message: str) -> !` | prints `panic: message` and the location to standard error and exits with status 101 |
| `assert` | `assert(condition: bool)` or `assert(condition: bool, message: str)` | panics if `condition` is false |

Floats print in the shortest form that reads back to the same value (`0.1`, `1e20`, `1.5e-7`, `NaN`, `inf`); a float with an integral value prints without a fraction (`2`).

```nex
fn main() {
    print("pi is about ")
    println(3.14159)
    println(1.0 / 3.0)
    println(2.0f32)
    println('N')
}
```

```output
pi is about 3.14159
0.3333333333333333
2
N
```

These built-ins are temporary: they will move into `std.io` and the prelude when modules exist ([ADR 0009](../decisions/0009-builtins-before-stdlib.md)).

## Planned modules

`std.io`, `std.fs`, `std.net`, `std.http`, `std.json`, `std.time`, `std.process`, `std.env`, `std.math`, `std.crypto`, `std.collections`, `std.sync`, `std.thread`, `std.test`, `std.log`. Each will document its API, errors, thread-safety, performance and platform behavior, with tested examples.
