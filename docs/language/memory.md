# Memory

Language version: 0.1. Status: **design** — see [memory-model.md](../specification/memory-model.md).

In v0.1 all values live in stack slots or registers and no heap memory is allocated by NEX code. The planned model: no garbage collector; values stored inline; heap allocation only through owning types (`Box`, `String`, `Vec`) that take an allocator; deterministic drops at scope end; `unsafe` blocks for raw pointers and foreign calls.
