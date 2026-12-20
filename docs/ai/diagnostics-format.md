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
| `fixes` | array of fix objects | edits that resolve the diagnostic, possibly empty; see below |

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
  "notes": [],
  "fixes": [
    {
      "message": "replace with `count`",
      "applicability": "maybe",
      "edits": [
        {
          "range": { "start": 42, "end": 46 },
          "line": 3,
          "column": 13,
          "end_line": 3,
          "end_column": 17,
          "new_text": "count"
        }
      ]
    }
  ]
}
```

Diagnostics are sorted by file, then position. Their order and content are deterministic.

## Codes

All codes with explanations and examples are listed in [ai/COMPILER_ERRORS.md](../../ai/COMPILER_ERRORS.md), generated from the compiler's registry. Areas: `LEX` lexical, `PARSE` syntax, `NAME` name resolution, `TYPE` types, `MUT` mutability, `CTRL` control flow, `CONST` constant evaluation, `UNSUP` not yet supported, `BUILD` toolchain. `OWN`, `BRW` and `UNSAFE` are reserved for the ownership checker.

## Fixes

A fix is a set of text edits that a tool can apply without reading the `help` text: replace the bytes in each edit's `range` (or between its line/column positions) with `new_text`. An insertion has an empty range. The edits of one fix never overlap.

| `applicability` | Meaning | Examples |
|---|---|---|
| `always` | Safe: applying it cannot change the meaning of a correct program. `nex fix` applies these by default. | add `mut` (NEX-E-MUT-001), remove an unneeded `mut` (NEX-W-MUT-001), prefix an unused name with `_` (NEX-W-NAME-001), move `{` onto the signature line (NEX-E-PARSE-001) |
| `maybe` | The most likely intent, which should be reviewed. `nex fix --all` applies these. | a misspelled name or type (NEX-E-NAME-001, NEX-E-NAME-003), an `as` conversion (NEX-E-TYPE-001), a wider literal suffix (NEX-E-TYPE-006), `=` for `==` used as a statement or a missing `-> T` (NEX-E-TYPE-005), a stub `fn main()` (NEX-E-NAME-004) |

Apply the fixes and re-check: one fix can uncover the next error. `nex fix` does this loop itself.

## Brief form

`nex check --brief` prints each diagnostic on one line, which costs fewer tokens than the source excerpt:

```text
bad.nex:3:13: error NEX-E-NAME-001: unknown name `cout`; help: did you mean `count`? [fix(maybe): replace with `count`]
```
