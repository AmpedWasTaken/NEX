# Command-line reference

`nex` version 0.1.0. Run `nex help` for a summary.

## Exit status

| Status | Meaning |
|---|---|
| 0 | success (warnings allowed) |
| 1 | the program has errors, the build failed, or `fmt --check` found unformatted files |
| 2 | usage error, unreadable file, or a command that is not implemented yet |

`nex run` exits with the program's own status (101 for a panic).

## Commands

| Command | Description |
|---|---|
| `nex check [--json] [--brief] <path>...` | Check files or directories (recursively, `*.nex`) without building. `--brief` prints one line per diagnostic, with its help and fix, and no source excerpt. |
| `nex fix [--all] [--dry-run] [--json] <path>...` | Apply the fixes attached to diagnostics and re-check, up to 10 rounds. By default only fixes marked `always` (safe; they do not change what a correct program means); `--all` also applies `maybe` fixes (a likely intent: a cast, a renamed name). `--dry-run` writes nothing and, for one file, prints the fixed text. Exit 1 if errors remain. |
| `nex fmt [--check] [--stdout] [--json] <path>...` | Rewrite files in the canonical layout: 4-space indentation, one space around binary operators, comments kept, at most one blank line. Files with syntax errors are left alone. The result is checked to parse to the same program. `--check` changes nothing and exits 1 if a file is not formatted. |
| `nex context [--json] [--no-reference] <path>...` | A compact Markdown summary for a model's context window: every file's functions and constants as signatures with docs, the current diagnostics in `--brief` form, and the one-page language reference. |
| `nex mcp` | Serve the compiler as Model Context Protocol tools over stdin/stdout ([mcp-server.md](../ai/mcp-server.md)). |
| `nex build <file> [-o out] [-O 0-3] [--release] [--overflow panic\|wrap] [--target triple] [-g] [--keep-temps] [--timings] [--stats] [--emit-optimized-ir] [--json]` | Compile to a native executable. `--overflow wrap` makes integer `+`, `-`, `*` and negation wrap instead of panicking (division and shift checks stay; [ADR 0012](../decisions/0012-opt-in-wrapping-arithmetic.md)). Default output: the file name without `.nex` (plus `.exe` on Windows). `--release` is `-O 2`. `--keep-temps` writes the generated LLVM IR next to the output (`<output>.ll`). The C runtime is compiled once and cached (see `NEX_CACHE_DIR`). `--timings`, `--stats` and `--emit-optimized-ir` are described under [Build diagnostics](#build-diagnostics). |
| `nex run <file> [build flags] [-- args...]` | Build to a temporary directory and run. Arguments after `--` are passed to the program (which cannot read them yet). |
| `nex explain <code> [--json]` / `nex explain --list [--json]` | Explain a diagnostic code, with an example and a fix. |
| `nex tokens <file> [--json]` | Print the token stream, including inserted statement terminators. |
| `nex ast <file>` | Print the syntax tree as JSON. |
| `nex ir <file> [--json] [--func name]` | Print NEX IR. Fails if the program has errors. |
| `nex llvm <file> [-o file.ll] [--target triple] [--overflow panic\|wrap]` | Print or write the generated LLVM IR. |
| `nex symbols <path>... [--json]` | List top-level functions and constants with signatures, docs and locations. |
| `nex type <file>:<line>:<col> [--json]` | Show the type (and constant value, if any) of the innermost expression at a position. |
| `nex version [--json]` | Print compiler, language and edition versions. |

Flags may appear before or after file arguments.

## Build diagnostics

`nex build` (and `nex run`) take three flags for looking inside a build:

- `--timings` prints the time spent in each stage: parsing and checking, lowering to NEX IR, the NEX optimizer (and each of its passes, slowest first, with repeated runs added up), emitting LLVM IR, finding or compiling the cached runtime object, and clang (LLVM optimization, code generation and linking).
- `--stats` prints functions, blocks, instructions and remaining safety checks (per kind) before and after the NEX optimizer, plus the size of the LLVM IR and of the executable.
- `--emit-optimized-ir` writes the NEX IR after optimization next to the output, as `<output without extension>.nexir`.

With `--json`, the `artifact` object always carries `timings` and `stats`, whichever flags are given.

During a build the optimizer verifies the IR before the first pass and after the last one. `nex ir` and `nex llvm` verify it after every pass, so an internal error names the pass that produced invalid IR; set `NEX_VERIFY_EACH=1` to do the same in a build.

## JSON output

Every `--json` output is one JSON object with `nex_version`, `language_version` and `schema` (currently `1`). Diagnostic objects are described in [diagnostics-format.md](../ai/diagnostics-format.md). Field names are stable within a schema version; new fields may be added.

## Environment

| Variable | Effect |
|---|---|
| `NEX_CLANG` | full path of the clang executable to use |
| `NEX_CACHE_DIR` | where the compiled runtime and the clang version are cached (default: `nex` in the user cache directory, e.g. `%LocalAppData%\nex`) |

## Planned commands

`new`, `init`, `add`, `remove`, `update`, `install`, `test`, `doc`, `clean`, `api`, and the `inspect`, `deps`, `security` and `explain-project` tools. They are recognized, print "not yet implemented", and exit with status 2.
