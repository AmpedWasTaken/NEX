# NEX for AI agents: overview

NEX is designed so that an AI agent can write correct code, check it, and fix mistakes without guessing.

## What exists today (0.1)

| Capability | How |
|---|---|
| Machine-readable diagnostics | `nex check --json`: stable codes, exact ranges, help, and fixes as text edits ([format](diagnostics-format.md)); `nex check --brief` for one line per diagnostic |
| Automatic repair | `nex fix`: applies the safe fixes and re-checks; `--all` adds the likely ones |
| One canonical layout | `nex fmt`: agents never have to decide on formatting, and diffs stay small |
| Project context in one call | `nex context`: signatures, docs, diagnostics and the language reference, sized for a context window ([context-generation.md](context-generation.md)) |
| An MCP server | `nex mcp`: reference, check, fix, format, run, explain, symbols, type-at and inspect as tools ([mcp-server.md](mcp-server.md), [setup](../../ai/MCP_SETUP.md)) |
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

An LSP server, `nex api` for public API extraction, and an agent benchmark that measures how often agents succeed with and without these tools (milestone M7).
