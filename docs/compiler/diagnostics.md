# Diagnostics

Package `compiler/diagnostics`. Reference of all codes: [ai/COMPILER_ERRORS.md](../../ai/COMPILER_ERRORS.md) (generated). JSON format: [docs/ai/diagnostics-format.md](../ai/diagnostics-format.md).

## Codes

A code is `NEX-<S>-<AREA>-<NNN>`: severity `E` or `W`; area `LEX`, `PARSE`, `NAME`, `TYPE`, `MUT`, `CTRL`, `CONST`, `UNSUP`, `BUILD` (reserved for later: `OWN`, `BRW`, `UNSAFE`); a three-digit number. Codes are registered in `codes.go` with a title, an explanation, an example that produces the code and a corrected example. `Bag.Report` panics on unregistered codes.

## Adding a diagnostic

1. Register the code in `codes.go` with `Bad` and `Good` examples.
2. Report it from the compiler with a message that names the offending thing, and `WithHelp` lines that say how to fix it.
3. Add a line to a `tests/testdata/check/*.nex` fixture with `//~ CODE`.
4. Run `go run ./scripts/gendocs` and commit the regenerated `ai/COMPILER_ERRORS.md`.

## Text format

```
examples/bad.nex:3:13: error[NEX-E-NAME-001]: unknown name `cout`
 3 |     println(cout)
   |             ^^^^
  = help: did you mean `count`?
```

Errors and warnings are sorted by file and position. `nex check` exits with status 1 when there are errors (warnings alone exit 0).
