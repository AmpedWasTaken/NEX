# Structs

Language version: 0.1. Status: **planned** — parsed, rejected with NEX-E-UNSUP-001.

A struct is a nominal type with named fields, declared with `type`:

```nex unsupported
type User = {
    id: u64
    name: str
    active: bool
}
```

Planned semantics: fields are accessed with `.`; struct literals name every field (`User { id: 1, name: "a", active: true }`, with `name` shorthand for `name: name`); fields are private to the module unless marked `pub`; structs are moved, not copied, unless declared `copy` (see [memory-model.md](../specification/memory-model.md)); field layout follows declaration order with natural alignment unless the compiler is allowed to reorder (to be decided before 1.0). Fields cannot have reference types ([ADR 0006](../decisions/0006-ownership-model.md)).
