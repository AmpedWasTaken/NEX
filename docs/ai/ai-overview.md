# NEX for AI agents: overview

NEX is designed so that an AI agent can write correct code, check it, and fix mistakes without guessing.

## What exists today (0.1)

| Capability | How |
|---|---|
| Machine-readable diagnostics | `nex check --json`: stable codes, exact ranges, fix suggestions ([format](diagnostics-format.md)) |
| Explanations with examples | `nex explain <code> --json`, and [ai/COMPILER_ERRORS.md](../../ai/COMPILER_ERRORS.md) |
| Program introspection | `nex symbols --json`, `nex type file:line:col --json`, `nex ast`, `nex tokens --json`, `nex ir --json` |
| A compact language reference | [ai/LANGUAGE_QUICK_REFERENCE.md](../../ai/LANGUAGE_QUICK_REFERENCE.md) |
| A system prompt for agents | [ai/NEX_SYSTEM_PROMPT.md](../../ai/NEX_SYSTEM_PROMPT.md) |
| Honest feature status | unimplemented features fail with NEX-E-UNSUP-001 instead of being accepted or misreported |

## Design choices that help agents

- One way to write most things; no implicit conversions; no operator overloading or macros.
- Signatures are always explicit, so a function can be used from its signature alone.
- Newline-terminated statements with a small, fixed rule; `nex tokens` shows exactly where statements end.
- Every documentation example is compiled by the test suite, so examples cannot silently go stale.

## Planned

`nex context` ([context-generation.md](context-generation.md)), an MCP server ([mcp-server.md](mcp-server.md)), an LSP server, `nex api` for public API extraction, and structured fix-its that tools can apply automatically.
