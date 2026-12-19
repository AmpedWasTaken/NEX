# Diagnostics format

Diagnostics are produced by every phase of the compiler and printed as text or, with `--json`, as objects in a `diagnostics` array.

## Object

| Field | Type | Meaning |
|---|---|---|
| `code` | string | stable code `NEX-<E|W>-<AREA>-<NNN>`; never reused for another meaning |
| `severity` | `"error"` or `"warning"` | errors prevent building; warnings do not |
| `message` | string | one line, names the offending item |
| `file` | string | path as given on the command line, with `/` separators |
| `line`, `column` | integers | start position, 1-based; columns count code points |
| `end_line`, `end_column` | integers | end position (exclusive) |
| `range` | `{start, end}` | byte offsets into the file (end exclusive) |
| `help` | array of strings | suggested fixes, possibly empty |
| `notes` | array of `{message, file, line, column}` | related locations (for example, the earlier definition of a duplicate name), possibly empty |

Example (`println(cout)` where `count` exists):

```json
{
  "code": "NEX-E-NAME-001",
  "severity": "error",
  "message": "unknown name `cout`",
  "file": "bad.nex",
  "line": 3,
  "column": 13,
  "end_line": 3,
  "end_column": 17,
  "range": { "start": 42, "end": 46 },
  "help": ["did you mean `count`?"],
  "notes": []
}
```

Diagnostics are sorted by file, then position. Their order and content are deterministic.

## Codes

All codes with explanations and examples are listed in [ai/COMPILER_ERRORS.md](../../ai/COMPILER_ERRORS.md), generated from the compiler's registry. Areas: `LEX` lexical, `PARSE` syntax, `NAME` name resolution, `TYPE` types, `MUT` mutability, `CTRL` control flow, `CONST` constant evaluation, `UNSUP` not yet supported, `BUILD` toolchain. `OWN`, `BRW` and `UNSAFE` are reserved for the ownership checker.

## Planned

Machine-applicable fix-its (`fixes: [{range, replacement}]`) so that tools can apply suggestions without parsing `help` text.
