# Context generation

`nex context <path>...` prints a compact description of NEX code for a model's context window, so an agent can start work on a project without reading every file.

It contains, in this order:

1. one line with the compiler and language versions, the number of files, errors and warnings, and the commands to use;
2. for each file, its module and every function and constant as a signature with its `///` documentation and line number, in a `nex` code block (bodies are left out), followed by the file's diagnostics, one line each, in the `nex check --brief` form, including fixes;
3. the one-page language reference ([ai/LANGUAGE_QUICK_REFERENCE.md](../../ai/LANGUAGE_QUICK_REFERENCE.md)); leave it out with `--no-reference` when the agent already has it.

Example, for one file:

````text
# NEX project context

NEX 0.1.0 (language 0.1). 1 file(s), 0 error(s), 0 warning(s).
Tools: `nex check --brief`, `nex fix`, `nex run`, `nex explain <code>`.

## ai/examples/primes.nex (module main)

```nex
const LIMIT: u32 = 50 // line 3
/// Reports whether n is prime.
fn is_prime(n: u32) -> bool // line 6
fn main() // line 20
```
````

`--json` gives the same information as an object with `files` (each with `file`, `module`, `errors`, `warnings`, `symbols` as in `nex symbols --json`, and `diagnostics` as brief lines), `summary` and, unless `--no-reference`, `reference`.

The MCP server offers the reference as the `nex_reference` tool and the symbols as `nex_symbols` ([mcp-server.md](mcp-server.md)).

## Planned

`nex api` (the public API of a package once packages exist) and dependency information.
