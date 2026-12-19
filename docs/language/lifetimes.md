# Lifetimes

Language version: 0.1. Status: **design** — see [memory-model.md §4](../specification/memory-model.md#4-lifetimes).

NEX has no lifetime syntax. Lifetimes are inferred inside functions. A function may return a reference only when it borrows from a single reference parameter or from `self`, and structs cannot hold references. These two rules make annotations unnecessary ([ADR 0006](../decisions/0006-ownership-model.md)).
