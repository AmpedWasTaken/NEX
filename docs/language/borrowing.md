# Borrowing

Language version: 0.1. Status: **design** — see [memory-model.md §3](../specification/memory-model.md#3-borrowing). References are rejected with NEX-E-UNSUP-001.

`&value` borrows shared (many readers), `&mut value` borrows exclusively (one writer). A borrow lasts until its last use. While a value is borrowed it cannot be moved; while it is mutably borrowed nothing else can use it.

```nex unsupported
fn inspect(value: &str) {
    println(value)
}
```
