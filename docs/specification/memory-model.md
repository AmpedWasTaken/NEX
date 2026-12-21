# NEX memory model and ownership

Language version: 0.1. Status: **design — not implemented.** v0.1 has copyable scalar types, `str` literals and fixed-size scalar arrays, so no ownership checking happens yet. This document fixes the rules that the ownership checker (roadmap milestone M4) will implement, so that earlier features are designed to fit them. Examples here are marked `planned` and are not compiled by the test suite.

Decisions and their rationale are recorded in [ADR 0006](../decisions/0006-ownership-model.md).

## 1. Goals

1. **No undefined behavior in safe code.** Safe code cannot read freed memory, read uninitialized memory, race on data, or index out of bounds.
2. **No garbage collector.** Memory is freed at statically known points.
3. **Fewer annotations than Rust.** No lifetime parameters in v1 of the model. Lifetimes are inferred inside functions, and signatures follow fixed rules, so that code generators (human or AI) never write lifetime syntax.
4. **Predictable costs.** Moves are memcpys, borrows are pointers, drops run at the end of scope. Nothing is reference-counted unless the type says so.

## 2. Values and ownership

Every value has exactly one **owner**: a variable, a parameter, a field of another value, or a temporary.

- When the owner goes out of scope, the value is **dropped**: its `Drop` implementation (if any) runs, then its fields are dropped in declaration order. Variables are dropped in reverse order of declaration at the end of their block.
- Assigning a value, passing it to a function, or returning it **moves** it: ownership transfers and the source can no longer be used.

```nex planned
fn consume(value: String) {
    println(value)
}   // `value` is dropped here

fn main() {
    let message = String.from("Hello")
    consume(message)          // ownership moves into `consume`
    println(message)          // error NEX-E-OWN-001: use of moved value `message`
}
```

### 2.1 Copy types

A type is **Copy** if duplicating its bytes is a valid copy and it has no `Drop`. Copy values are copied instead of moved, and the source stays usable. Copy types are: all integer and float types, `bool`, `char`, `()`, `str` (a borrowed slice of immutable static or borrowed data), shared references `&T`, fixed-size arrays of Copy components, and structs, enums and tuples whose components are all Copy **and** that are declared `copy` (planned syntax: `copy type Point = { x: i32, y: i32 }`). Copy is opt-in for user types so that adding a non-Copy field later is a visible API change.

### 2.2 Moves and control flow

The checker tracks, at every program point, whether each variable is *initialized*, *moved*, or *maybe moved* (moved on some paths). Using a moved or maybe-moved variable is an error. Assigning a new value to a moved `mut` variable re-initializes it.

```nex planned
fn main() {
    let mut s = String.from("a")
    if cond() {
        consume(s)
    }
    println(s)      // error NEX-E-OWN-002: `s` may have been moved (moved on line 4)
    s = String.from("b")
    println(s)      // ok: re-initialized
}
```

Moving out of a field of a value moves only that field (a *partial move*); the containing value can no longer be used as a whole, but its other fields can. Moving out of a value behind a reference is an error; use `clone()` or `std.mem.replace`.

## 3. Borrowing

A **reference** borrows a value without taking ownership.

- `&value` creates a **shared** reference `&T`. Any number of shared references to a value may exist at once. The value cannot be mutated or moved while they exist.
- `&mut value` creates a **mutable** reference `&mut T`. While it exists, no other reference to the value may be used, and the owner cannot use the value directly. The value must be declared `mut`.

This is the **aliasing XOR mutation** rule: at any point, a value has either one active mutable reference or any number of active shared references.

```nex planned
fn inspect(value: &String) {
    println(value)
}

fn append(value: &mut String) {
    value.push("!")
}

fn main() {
    let mut s = String.from("hi")
    inspect(&s)
    append(&mut s)
    let r = &s
    append(&mut s)      // error NEX-E-BRW-001: `s` is borrowed by `r`, which is used below
    println(r)
}
```

A borrow is **active** from its creation to its last use (non-lexical lifetimes), not to the end of the scope. In the example above, removing `println(r)` makes the program valid.

### 3.1 Field borrows

Borrows of distinct fields of a struct are independent: `&mut p.x` and `&mut p.y` may coexist. Borrowing a field also borrows the whole value for the same duration in the conflicting sense: while `&mut p.x` is active, `p` cannot be used as a whole. Indexing (`v[i]`) borrows the whole collection, because the checker cannot prove two indices differ.

### 3.2 Methods

`fn f(&self)` borrows the receiver shared, `fn f(&mut self)` borrows it mutably, and `fn f(self)` takes ownership. Method calls borrow automatically: `s.len()` is `String.len(&s)`.

## 4. Lifetimes

A **lifetime** is the region of the program during which a reference is used. NEX infers every lifetime; there is no lifetime syntax.

### 4.1 Inside a function

The checker computes, for each reference, the set of program points where it is live, and checks that the borrowed value is not moved, mutated in a conflicting way, or dropped at any of those points. A reference may not outlive its referent:

```nex planned
fn main() {
    let r: &String
    {
        let s = String.from("short")
        r = &s
    }               // error NEX-E-BRW-002: `s` is dropped here while still borrowed
    println(r)
}
```

### 4.2 Function signatures

Lifetimes are not written in signatures. Instead, a function that **returns a reference** must satisfy one of these rules, checked at the definition:

1. **Single source.** If exactly one parameter is a reference (or contains references), the returned reference borrows from that parameter.
2. **Receiver.** If the function is a method with `&self` or `&mut self`, the returned reference borrows from `self`.
3. Otherwise, returning a reference is an error (NEX-E-BRW-003) that suggests returning an owned value.

At call sites, the result keeps the source argument borrowed for as long as the result is used. This covers the common cases (`fn first(v: &Vec<T>) -> &T`, `fn name(&self) -> &str`) and rejects only signatures whose borrowing would be ambiguous.

### 4.3 References in data structures

In v1 of the model, **struct and enum fields cannot have reference types** (NEX-E-BRW-004). Data structures own their contents; to refer to data elsewhere, store an index, a key, an owned copy, or a shared handle (`Rc`/`Arc`). This removes the need for lifetime parameters on types, which are the main source of lifetime syntax in Rust. Closures that capture references (section 6) are the one place where a value holds a borrow; they cannot be stored in structs or returned.

Lifting this restriction (with explicit lifetime parameters) is a possible future extension, recorded in the ADR.

### 4.4 Generic lifetime constraints

Because references cannot be stored in types and returned references have a single source, generic code needs no lifetime bounds: a type parameter `T` may be instantiated with a reference type only in function-local positions, and the borrow checker checks each instantiation's body as if it were written out (checking happens on the generic body with references treated as opaque, borrow-carrying values; monomorphization does not re-run it).

## 5. Allocation

- Values are stored inline: in a variable's stack slot, in a field, or in a collection's buffer. Nothing is heap-allocated implicitly.
- Heap allocation happens only through types that own heap memory: `Box<T>`, `String`, `Vec<T>`, `HashMap<K, V>` and others. Each documents when it allocates.
- Allocating types take an allocator, defaulting to the global allocator (the C `malloc`/`free` of the platform). An allocator interface (`std.alloc.Allocator`) allows arenas and fixed buffers.
- Allocation failure panics in the default API; `try_` variants return `Result`.

## 6. Closures

A closure captures variables from its environment by **shared borrow** if it only reads them, by **mutable borrow** if it mutates them, and by **move** if it is declared `move |...|` (planned) or must outlive the scope (for example when sent to another thread). Capturing follows the borrowing rules above. A closure that captures borrows is a local value: it can be called and passed to functions as a parameter of `fn`-trait type, but not stored in a struct or returned.

## 7. Panics

A panic prints a message and the source location to standard error and terminates the process with exit status 101. In this version panics **abort**: they do not unwind, and destructors do not run. Operating-system resources are released by process exit. Unwinding (so that a panicking thread can be joined) is a possible future extension; code must not rely on destructors running during a panic.

## 8. Unsafe code

`unsafe { ... }` blocks and `unsafe fn` permit exactly these additional operations:

1. dereferencing raw pointers `*const T` and `*mut T`;
2. calling `unsafe fn` (including foreign functions);
3. accessing mutable global state;
4. implementing `unsafe trait`s such as `Send` and `Sync`.

Nothing else changes inside `unsafe`: types, borrowing of references and bounds checks still apply. An `unsafe` block is a promise by its author that the operations above uphold the invariants of section 1; the compiler cannot check that promise. Safe abstractions (like `Vec`) are built on small, documented `unsafe` cores.

## 9. Undefined behavior

Safe code cannot cause undefined behavior. Unsafe code causes undefined behavior if it: dereferences a dangling, unaligned or null raw pointer; creates a `&mut T` that aliases another active reference; produces an invalid value (a `bool` other than 0/1, a `char` that is not a scalar value, an invalid enum tag); causes a data race; or calls a foreign function in violation of its contract.

## 10. Bounds checking

Indexing arrays, slices and collections checks the index at run time and panics with `index out of bounds` unless the compiler proves the index in range (for example inside `for i in 0..v.len()` with `v` not modified). The check is part of the language semantics; optimizations may remove only checks that are proven redundant.

## 11. Diagnostics reserved for this model

| Code | Meaning |
|---|---|
| NEX-E-OWN-001 | use of a moved value |
| NEX-E-OWN-002 | use of a possibly moved value |
| NEX-E-OWN-003 | move out of a borrowed value |
| NEX-E-BRW-001 | conflicting borrow |
| NEX-E-BRW-002 | value dropped while borrowed |
| NEX-E-BRW-003 | returned reference has no single source |
| NEX-E-BRW-004 | reference type in a struct or enum field |
| NEX-E-UNSAFE-001 | unsafe operation outside `unsafe` |

These codes are reserved and **not yet registered**: the compiler does not emit them in v0.1.
