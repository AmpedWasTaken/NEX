# NEX language specification (index)

The normative specification for NEX 0.1 is in the repository's `docs/specification/` directory. In case of disagreement, the specification wins over guides, and the compiler's actual behavior is recorded as a bug in STATUS.md.

| Topic | Document | Status |
|---|---|---|
| Grammar | [grammar.ebnf](../docs/specification/grammar.ebnf) | complete for 0.1; also covers planned syntax, marked `[unsupported]` |
| Types, expressions, statements | [type-system.md](../docs/specification/type-system.md) | normative for 0.1 |
| Ownership and borrowing | [memory-model.md](../docs/specification/memory-model.md) | design, not implemented |
| Concurrency | [concurrency-model.md](../docs/specification/concurrency-model.md) | design draft |
| Versions and stability | [compatibility.md](../docs/specification/compatibility.md) | normative |
| Design decisions | [decisions/](../docs/decisions/README.md) | ADRs 0001–0011 |
