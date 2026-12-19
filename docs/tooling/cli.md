# Command-line reference

`nex` version 0.1.0. Run `nex help` for a summary.

## Exit status

| Status | Meaning |
|---|---|
| 0 | success (warnings allowed) |
| 1 | the program has errors, or the build failed |
| 2 | usage error, unreadable file, or a command that is not implemented yet |

`nex run` exits with the program's own status (101 for a panic).

## Commands

| Command | Description |
|---|---|
| `nex check [--json] <path>...` | Check files or directories (recursively, `*.nex`) without building. |
| `nex build <file> [-o out] [-O 0-3] [--release] [--target triple] [-g] [--keep-temps] [--json]` | Compile to a native executable. Default output: the file name without `.nex` (plus `.exe` on Windows). `--release` is `-O 2`. `--keep-temps` keeps the `.ll` and runtime files and prints their directory. |
| `nex run <file> [build flags] [-- args...]` | Build to a temporary directory and run. Arguments after `--` are passed to the program (which cannot read them yet). |
| `nex explain <code> [--json]` / `nex explain --list [--json]` | Explain a diagnostic code, with an example and a fix. |
| `nex tokens <file> [--json]` | Print the token stream, including inserted statement terminators. |
| `nex ast <file>` | Print the syntax tree as JSON. |
| `nex ir <file> [--json] [--func name]` | Print NEX IR. Fails if the program has errors. |
| `nex llvm <file> [-o file.ll] [--target triple]` | Print or write the generated LLVM IR. |
| `nex symbols <path>... [--json]` | List top-level functions and constants with signatures, docs and locations. |
| `nex type <file>:<line>:<col> [--json]` | Show the type (and constant value, if any) of the innermost expression at a position. |
| `nex version [--json]` | Print compiler, language and edition versions. |

Flags may appear before or after file arguments.

## JSON output

Every `--json` output is one JSON object with `nex_version`, `language_version` and `schema` (currently `1`). Diagnostic objects are described in [diagnostics-format.md](../ai/diagnostics-format.md). Field names are stable within a schema version; new fields may be added.

## Environment

| Variable | Effect |
|---|---|
| `NEX_CLANG` | full path of the clang executable to use |

## Planned commands

`new`, `init`, `add`, `remove`, `update`, `install`, `test`, `fmt`, `doc`, `clean`, `context`, `api`, and the `inspect`, `deps`, `security` and `explain-project` tools. They are recognized, print "not yet implemented", and exit with status 2.
