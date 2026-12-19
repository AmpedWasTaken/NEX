# Concurrency

Language version: 0.1. Status: **design draft** — see [concurrency-model.md](../specification/concurrency-model.md). Nothing is implemented.

Planned: scoped threads, `Send`/`Sync` checking for data-race freedom, `std.sync` primitives and channels, and a `parallel.map` built on a work-stealing pool with defined ordering, error propagation and cancellation.
