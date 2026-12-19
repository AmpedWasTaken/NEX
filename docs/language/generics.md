# Generics

Language version: 0.1. Status: **planned** — parsed, rejected with NEX-E-UNSUP-001.

```nex unsupported
fn identity<T>(value: T) -> T {
    value
}
```

Planned semantics: type parameters are declared in `<...>` with optional trait bounds (`T: Display + Clone`); generic functions are type-checked once against their bounds and compiled by monomorphization (one copy per instantiation, static dispatch). Type arguments are inferred at call sites.
