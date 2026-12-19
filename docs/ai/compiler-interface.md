# Compiler interface

The compiler is used by tools through the `nex` command with `--json`. This page lists the JSON outputs; the full command list is in [tooling/cli.md](../tooling/cli.md).

Every JSON object carries `nex_version`, `language_version` and `schema` (integer, currently 1). A schema version changes only on incompatible changes; fields may be added within a version.

## `nex check --json <paths>`

```json
{
  "success": false,
  "summary": { "errors": 1, "warnings": 0, "files": 1 },
  "diagnostics": [ { "code": "NEX-E-NAME-001", "...": "see diagnostics-format.md" } ]
}
```

`build --json` returns `success` and `diagnostics`, and on success an `artifact` object: `{"output", "clang", "optimization", "target", "duration_ms"}`.

## `nex explain <code> --json`

```json
{
  "code": "NEX-E-MUT-001",
  "severity": "error",
  "title": "assignment to immutable binding",
  "explanation": "Bindings are immutable by default. ...",
  "bad_example": "fn main() {\n    let count = 0\n    count += 1\n}\n",
  "good_example": "fn main() {\n    let mut count = 0\n    count += 1\n    println(count)\n}\n"
}
```

`nex explain --list --json` returns `{"codes": [...]}` with the same objects.

## `nex symbols --json <paths>`

```json
{
  "symbols": [
    {
      "name": "main", "qualified_name": "main.main", "kind": "function",
      "type": "fn()", "signature": "fn main()", "pub": false, "doc": "",
      "file": "examples/hello.nex", "line": 1, "column": 4
    }
  ],
  "diagnostics": []
}
```

`kind` is `function` or `constant`; constants also have `value` (the compile-time value as text).

## `nex type <file>:<line>:<col> --json`

```json
{
  "found": true, "node": "IntLit", "expression": "1", "type": "i32", "constant": "1",
  "span": { "start": 28, "end": 29, "line": 2, "column": 17, "end_line": 2, "end_column": 18 }
}
```

Lines and columns are 1-based; columns count Unicode code points.

## Other outputs

- `nex tokens --json`: `{"tokens": [{"kind", "text", "span"}...], "diagnostics": [...]}`; inserted terminators have kind `newline` and empty text.
- `nex ast`: the syntax tree (see [compiler/parser.md](../compiler/parser.md#ast)).
- `nex ir --json`: functions, locals, blocks and instructions as strings plus structure.
