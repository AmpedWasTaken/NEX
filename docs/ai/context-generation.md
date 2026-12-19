# Context generation

Status: **planned (milestone M7). `nex context` currently prints "not yet implemented".**

`nex context` will write an AI-readable description of a project: its modules, public APIs, type definitions, dependencies, conventions and known diagnostics, sized to fit a model's context window.

Available today:

- `nex symbols --json <dir>` — every function and constant with signature, documentation and location.
- `nex check --json <dir>` — current diagnostics.
- the static bundle in [`ai/`](../../ai/README.md).
