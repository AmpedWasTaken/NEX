# Versioning and compatibility

Language version: 0.1.

## Versions

| Version | Where | Meaning |
|---|---|---|
| Compiler version | `nex version`, `internal/version` | semantic version of the tool (`0.1.0`) |
| Language version | every reference document, `nex version` | the language a compiler implements (`0.1`) |
| Edition | `nex.toml` (planned) | a frozen snapshot of syntax that projects opt into (`2026`) |
| JSON schema version | `"schema"` field of every `--json` output | version of machine-readable formats (`1`) |

Before 1.0, minor language versions may change the language. Each change is listed in CHANGELOG.md with migration notes.

## Stability promises (from 0.1)

- **Diagnostic codes are permanent.** A code never changes meaning. A code the compiler stops emitting stays registered as retired.
- **JSON output is additive.** New fields can appear in any release. Removing a field or changing its meaning increments `schema`.
- **Rejected code stays rejected until implemented.** Constructs the parser accepts but the compiler does not support produce NEX-E-UNSUP-001; they are never silently ignored.

## Keeping documentation true

Documentation cannot silently drift from the compiler, because the test suite (`go test ./...`) checks it:

1. **Every NEX code block in every Markdown file is compiled** by `tests/docs_test.go`. The block's info string says what must happen:

   | Info string | Requirement |
   |---|---|
   | `nex` | a complete file that checks with no diagnostics; if followed by an `output` block, it is built, run, and its output compared |
   | `nex fragment` | statements, wrapped in a function, that check without errors |
   | `nex error=CODE` | must report `CODE` |
   | `nex unsupported` | must be rejected only with NEX-E-UNSUP-001; the test fails once the feature works, forcing the page to be updated |
   | `nex planned` | proposed syntax; not compiled |

   Any other `nex ...` info string fails the test.
2. **Generated references are checked.** `ai/COMPILER_ERRORS.md` is generated from the diagnostic registry by `go run ./scripts/gendocs`; a test fails if it is out of date.
3. **Diagnostic examples are compiled.** Each registered code's example must produce the code, and its corrected example must compile cleanly. Each code must be produced by at least one test.
4. **STATUS.md is the source of truth** for what is implemented. A pull request that changes what compiles must update STATUS.md, CHANGELOG.md, and the pages that describe the feature.

## Platform support

| Target | Status in 0.1 |
|---|---|
| x86-64 Windows (`x86_64-pc-windows-msvc`) | primary development platform; native run tests not yet verified (see STATUS.md) |
| x86-64 Linux, ARM64 Linux, ARM64 macOS | expected to work (the generated IR and runtime are portable C/LLVM) but not yet tested; CI for these is milestone M2 |

The compiler emits LLVM IR using opaque pointers, which requires LLVM 15 or newer. Native code generation has not yet been verified against a specific LLVM release; see STATUS.md.
