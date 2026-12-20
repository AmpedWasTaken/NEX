# MCP server

`nex mcp` runs a [Model Context Protocol](https://modelcontextprotocol.io) server on standard input and output. Setup for agents: [ai/MCP_SETUP.md](../../ai/MCP_SETUP.md).

## Protocol

- Transport: stdio, one JSON-RPC 2.0 message per line.
- Protocol versions: `2025-06-18`, `2025-03-26`, `2024-11-05` (the client's version is used when supported, otherwise the newest).
- Capabilities: `tools`. Methods: `initialize`, `ping`, `tools/list`, `tools/call`. Notifications are accepted and ignored.
- The `initialize` result includes `instructions` telling the agent to read the reference first and to use check, fix and run.

## Tools

All tools take either `source` (NEX program text) or `path` (a `.nex` file; for `nex_check` and `nex_symbols` also a directory). Source text is written to a temporary `main.nex`, and file names in results are reported as `main.nex`.

| Tool | Arguments | Result |
|---|---|---|
| `nex_reference` | — | the quick reference and the agent rules, as Markdown |
| `nex_check` | `source` or `path` | `nex check --json` output |
| `nex_fix` | `source` or `path`, `all`, `write` | `nex fix --json` output; without `write` (or with `source`) a dry run whose `content` is the fixed text |
| `nex_format` | `source` or `path`, `write` | the formatted text; with `path` and `write`, `nex fmt --json` output |
| `nex_run` | `source` or `path`, `release`, `overflow` (`panic` or `wrap`), `timeout_seconds` (default 10, max 120) | `success`, `stage` (`check`, `build` or `run`), `exit_code`, `stdout`, `stderr`, `timed_out`, `run_ms`, `diagnostics` |
| `nex_explain` | `code` (optional) | `nex explain --json`; without `code`, the list of all codes |
| `nex_symbols` | `source` or `path` | `nex symbols --json` output |
| `nex_type_at` | `source` or `path`, `line`, `column` | `nex type --json` output |
| `nex_inspect` | `source` or `path`, `view`: `tokens`, `ast`, `ir` or `llvm` | the corresponding output |

`isError` is set only when the tool itself fails (bad arguments, unreadable file, missing clang). A program with compile errors, or one that panics, is a normal result: read `success` and `diagnostics`.

Program output from `nex_run` is limited to 1 MiB per stream (`output_truncated` says when it was cut). The program cannot read standard input.

## Example exchange

```json
{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nex_check","arguments":{"source":"fn main() {\n    let x = 1\n    x += 1\n}\n"}}}
```

The result's text is a `nex check --json` object whose diagnostic NEX-E-MUT-001 carries a fix with `"applicability": "always"` inserting `mut ` before `x`; calling `nex_fix` with the same source returns the corrected program.
