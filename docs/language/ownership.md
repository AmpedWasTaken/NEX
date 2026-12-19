# Ownership

Language version: 0.1. Status: **design** — specified in [memory-model.md](../specification/memory-model.md), not implemented. All v0.1 types are copied, so no ownership errors can occur yet.

Summary: every value has one owner; assigning or passing a non-`copy` value moves it; using a moved value is a compile error (NEX-E-OWN-001); values are dropped when their owner goes out of scope.

```nex planned
fn consume(value: String) {
    println(value)
}

fn main() {
    let message = String.from("Hello")
    consume(message)
    println(message)   // error: use of moved value
}
```
