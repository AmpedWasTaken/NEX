# TODO

Technical debt and small tasks not covered by a roadmap milestone.

## Compiler

- [x] IR verifier: check definition order and dominance on entry-reachable paths.
- [x] `if` without expected type: an unsuffixed literal branch takes the other branch's type.
- [ ] Represent `-0.0` in constant evaluation.
- [x] Suppress type errors in a function body after a syntax error in it (unknown names, missing result).
- [ ] Debug information (DWARF/CodeView) from IR spans for `-g`.
- [ ] `nex check` with several files should share one module once modules exist.
- [ ] Unit tests for `compiler/semantic`, `compiler/ir` and `compiler/diagnostics` in their own packages (currently covered end-to-end by `tests/`).
- [x] CLI tests for argument parsing and exit codes.
- [ ] Fuzzing for lexer and parser (`go test -fuzz`).
- [x] Machine-applicable fix-its in diagnostics.
- [ ] More fixes: missing `as` in comparisons, missing `else` value, wrong argument count.

## Backend and runtime

- [ ] Test on Linux and macOS (milestone M2).
- [ ] 32-bit targets: `isize`/`usize` are fixed at 64 bits.

## Documentation

- [ ] License.
- [ ] A tutorial longer than the first-application page.
