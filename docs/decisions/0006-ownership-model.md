# ADR 0006: Ownership with inferred lifetimes and no references in data structures

Status: accepted as the design for milestone M4 (2026-12-19). Not implemented.

## Context

NEX must be memory safe without a garbage collector (like Rust) while staying simple to read and generate (like Go). Rust's main source of complexity for both humans and AI code generators is explicit lifetime annotations, which appear mostly on types that hold references and on functions returning references derived from several inputs.

## Decision

The model in [docs/specification/memory-model.md](../specification/memory-model.md): single ownership with moves, opt-in `copy` types, shared/mutable borrows with non-lexical lifetimes inferred inside functions, and **no lifetime syntax**. Two restrictions make this possible:

1. A function may return a reference only if it borrows from a single reference parameter or from `self`.
2. Struct and enum fields cannot be references.

## Consequences

- No lifetime parameters anywhere; signatures stay readable.
- Some Rust designs (zero-copy parsers holding `&str` into an input buffer, iterator structs borrowing a collection) must be written with indices, owned data, or library-provided iterator types. Standard library iterators can be implemented with internal `unsafe` and exposed through closures and `for` loops.
- If real programs show these restrictions are too strong, explicit lifetime parameters can be added later without breaking code that does not use them.
