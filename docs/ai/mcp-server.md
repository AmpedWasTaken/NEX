# MCP server

Status: **planned (milestone M7). Nothing described here exists yet.**

`nex mcp` will start a Model Context Protocol server over stdio exposing the compiler to agents. Planned tools: `compile_project`, `check_project`, `explain_error`, `get_language_reference`, `get_project_context`, `get_symbol_info`, `get_type_info`, `list_modules`, `list_dependencies`, `run_tests`, `format_code`, `search_symbols`, `get_public_api`, `analyze_memory_safety`, `inspect_ownership`, `suggest_fix`.

Each tool will return the same JSON objects as the corresponding `nex ... --json` command ([compiler-interface.md](compiler-interface.md)), so agents that use the CLI today can move to MCP without changes.

Until then, agents should call the CLI with `--json`.
