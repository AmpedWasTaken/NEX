# MCP setup

`nex mcp` serves the compiler as [Model Context Protocol](https://modelcontextprotocol.io) tools over stdio, so an AI agent can look up the language, check, fix, format and run NEX code without a shell.

## Connect an agent

Build `nex` (see the [README](../README.md#quick-start)) and register it as a stdio MCP server. Most MCP clients use a JSON entry like this:

```json
{
  "mcpServers": {
    "nex": {
      "command": "C:/path/to/nex.exe",
      "args": ["mcp"]
    }
  }
}
```

With Claude Code:

```powershell
claude mcp add nex -- C:/path/to/nex.exe mcp
```

`nex run` needs clang (LLVM 15+) on the machine running the server; all other tools work without it.

## Tools

| Tool | Does |
|---|---|
| `nex_reference` | returns the one-page language reference and the rules for writing NEX; call it first |
| `nex_check` | type-checks `source` text or a `path`; JSON diagnostics with codes, ranges, help and fixes |
| `nex_fix` | applies machine-applicable fixes, re-checking until none remain; returns the fixed text |
| `nex_format` | returns the code in canonical layout |
| `nex_run` | builds and runs; returns `exit_code`, `stdout`, `stderr` (101 = panic) |
| `nex_explain` | explains a diagnostic code with a failing and a corrected example |
| `nex_symbols` | lists functions and constants with signatures, docs and values |
| `nex_type_at` | the type and constant value at a line and column |
| `nex_inspect` | tokens, syntax tree, NEX IR or LLVM IR |

Source-based tools accept either `source` (program text, written to a temporary `main.nex`) or `path`. `nex_reference` takes no arguments; `nex_explain` takes a diagnostic code. For fixes and formatting, file writes require `write: true`; leave it unset to preview changes. `nex_run` executes native code locally, not in a sandbox. Review the source and use the host client’s permissions before allowing execution. Details: [docs/ai/mcp-server.md](../docs/ai/mcp-server.md).
