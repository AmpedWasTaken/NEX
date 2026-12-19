# ADR 0011: Struct declarations and paths

Status: accepted (2026-12-19)

## Decision

- Structs are declared `type Name = { field: Type ... }`, as in the specification. `type Name = Other` (without braces) is an alias. One keyword introduces every named type, which keeps the grammar small.
- All paths use `.`: modules (`crypto.jwt`), associated functions (`String.from`), enum variants (`Shape.Circle`). There is no `::`. The checker resolves what a path refers to.
- Generic arguments use `<...>` in types. In expressions, `<` is always the less-than operator; generic functions infer their arguments, and explicit arguments at call sites are not part of v0.1.
- Struct literals `Name { ... }` are not allowed directly in `if`, `while`, `for` and `match` heads.

## Consequences

The parser needs no symbol table to parse paths or generics. A field and a module member are syntactically identical, which the checker disambiguates.
