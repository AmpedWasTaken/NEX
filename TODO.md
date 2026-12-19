# TODO

Technical debt and small tasks not covered by a roadmap milestone.

## Compiler

- [ ] IR verifier: check that definitions dominate uses.
- [ ] `if` without expected type: infer the result type from both branches (see STATUS.md, known bugs).
- [ ] Represent `-0.0` in constant evaluation.
- [ ] Suppress type errors in a function body after a syntax error in it.
- [ ] Debug information (DWARF/CodeView) from IR spans for `-g`.
- [ ] `nex check` with several files should share one module once modules exist.
- [ ] Unit tests for `compiler/semantic`, `compiler/ir` and `compiler/diagnostics` in their own packages (currently covered end-to-end by `tests/`).
- [ ] CLI tests for argument parsing and exit codes.
- [ ] Fuzzing for lexer and parser (`go test -fuzz`).
- [ ] Machine-applicable fix-its in diagnostics.

## Backend and runtime

- [ ] Test on Linux and macOS (milestone M2).
- [ ] 32-bit targets: `isize`/`usize` are fixed at 64 bits.

## Documentation

- [ ] License.
- [ ] A tutorial longer than the first-application page.
