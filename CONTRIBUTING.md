# Contributing to NEX

## Setup

Go 1.22+ is required. LLVM/clang 15+ is needed to run the native tests (they are skipped without it).

```powershell
go build ./...
go vet ./...
go test ./...
```

All three must pass before a change is merged. Code must be `gofmt`-formatted.

## Rules

1. **Never claim an unimplemented feature works.** Documentation, examples, STATUS.md and diagnostics must match what the compiler does.
2. **Every NEX code block in Markdown is a test.** Use the info strings described in [compatibility.md](docs/specification/compatibility.md#keeping-documentation-true): `nex` (must compile cleanly; an `output` block after it is compared), `nex fragment`, `nex error=CODE`, `nex unsupported`, `nex planned`.
3. **Never silently accept an invalid program.** Unimplemented syntax must produce NEX-E-UNSUP-001.
4. **New diagnostics** are registered in `compiler/diagnostics/codes.go` with a failing and a corrected example, exercised in a `tests/testdata/check` fixture, and documented by running `go run ./scripts/gendocs`.
5. **New language features** need: grammar and spec updates, check fixtures for the errors, run fixtures for the behavior (checked at `-O0` and `-O2`), and documentation with tested examples.
6. **Significant design decisions** get an ADR in `docs/decisions/`.
7. Update STATUS.md and CHANGELOG.md in the same change.

## Tests

| Test | Location |
|---|---|
| Lexer and parser unit tests | `compiler/lexer`, `compiler/parser` |
| Diagnostics expected per line (`//~ CODE`) | `tests/testdata/check/*.nex` |
| Native programs with expected stdout/stderr/exit | `tests/testdata/run/*.nex` + `.out` |
| Registry examples, code coverage of all diagnostics | `tests/compiler_test.go` |
| Documentation examples, generated docs up to date | `tests/docs_test.go` |
| Example programs | `tests/examples_test.go` |

## Commits

Small, focused commits with a message explaining why. Keep `main` green.
