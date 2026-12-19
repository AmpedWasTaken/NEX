# Enums

Language version: 0.1. Status: **planned** — parsed, rejected with NEX-E-UNSUP-001.

```nex unsupported
enum Shape {
    Circle(f64)
    Rect { w: f64, h: f64 }
    Empty
}
```

Planned semantics: an enum value is exactly one variant; variants are written `Shape.Circle(1.0)`; `match` on an enum must be exhaustive, and a missing variant is a compile error that names it. `Option<T>` and `Result<T, E>` are ordinary enums in the prelude.
