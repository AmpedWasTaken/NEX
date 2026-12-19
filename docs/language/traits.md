# Traits

Language version: 0.1. Status: **planned** — parsed, rejected with NEX-E-UNSUP-001.

```nex unsupported
trait Display {
    fn display(self) -> str
}
```

Planned semantics: a trait declares methods a type must provide; types implement traits explicitly with `impl Display for User { ... }`; trait methods may have default bodies; calls are statically dispatched unless made through an explicit trait-object type. Coherence: an implementation must be in the module of the trait or of the type.
