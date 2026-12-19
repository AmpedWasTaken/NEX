# NEX concurrency model

Language version: 0.1. Status: **design draft — not implemented.** Nothing on this page compiles yet. It records the constraints that the memory model and standard library must satisfy so that concurrency can be added safely (roadmap milestone M6).

## 1. Goals

- **No data races in safe code**, enforced at compile time.
- **Structured concurrency**: tasks started in a scope finish (or are cancelled) before the scope ends, so a task can never outlive the data it borrows.
- **No hidden runtime.** OS threads and a work-stealing pool are library features; programs that do not use them pay nothing.
- **Errors propagate.** A failing task's error reaches the code that waits for it.

## 2. Thread safety markers

Two compiler-known marker traits classify types:

- `Send`: a value can be moved to another thread.
- `Sync`: a value can be shared between threads through `&T` (`T` is `Sync` when `&T` is `Send`).

The compiler derives both automatically from a type's fields. Types with interior mutability that is not thread-safe (such as `Rc`, `Cell`) are neither. Implementing them manually requires `unsafe impl`.

## 3. Threads

`std.thread.scope` runs a block in which threads may be spawned. Every spawned thread is joined before `scope` returns, so threads may borrow local data:

```nex planned
fn main() {
    let data = vec[1, 2, 3]
    let total = thread.scope(|s| {
        let a = s.spawn(|| sum(&data[0..2]))
        let b = s.spawn(|| sum(&data[2..]))
        a.join()? + b.join()?
    })
    println(total)
}
```

Spawned closures must be `Send`; the data they borrow must be `Sync`. Unscoped `thread.spawn` requires `move` closures that own all their data.

## 4. `parallel.map` (proposed)

The specification proposal `parallel.map(items, |item| process(item))` is defined as:

- **Scheduling:** items are processed on the global work-stealing pool, whose size defaults to the number of hardware threads. The call blocks until all items are done; result order matches input order.
- **Borrowing:** the closure may borrow its environment shared (it must be `Sync`); each call receives one item by value or by `&` depending on whether `items` is consumed or borrowed.
- **Errors:** if the closure returns `Result`, `parallel.map` returns `Result<Vec<T>, E>` with the first error in input order; remaining work is cancelled.
- **Cancellation:** cancellation is cooperative: items not yet started are skipped; running items finish.
- **Panics:** a panic in any item aborts the process (section 7 of the memory model).

## 5. Synchronization primitives

`std.sync` will provide `Mutex<T>` (data is only reachable through the lock guard), `RwLock<T>`, atomics with explicit memory orderings following the C++20 model, `Once`, and channels (`mpsc` and `mpmc`, bounded and unbounded). `Mutex<T>` is `Sync` when `T` is `Send`.

## 6. Memory ordering

Safe code observes sequentially consistent behavior for data protected by locks and channels. Atomics expose `Relaxed`, `Acquire`, `Release`, `AcqRel` and `SeqCst` with C++20 semantics, which LLVM implements directly.

## 7. Async

Async/await (`async` and `await` are reserved keywords) is deliberately deferred until threads, ownership and the standard library are stable. A decision on stackless futures versus green threads will be recorded as an ADR.
