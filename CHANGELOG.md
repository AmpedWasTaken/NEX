# Changelog

All notable changes to NEX are recorded here. Versions follow [compatibility.md](docs/specification/compatibility.md).

## [Unreleased] — 0.1.0 (first milestone)

### Added

- Language design: specification for language 0.1 (grammar, type system), design documents for the memory and concurrency models, and ADRs 0001–0011.
- Compiler, written in Go:
  - lexer with newline statement termination, all literal forms, nested comments and Unicode identifiers;
  - parser for the full planned syntax with error recovery and precise spans;
  - semantic analysis for language 0.1: scopes and shadowing, type inference for literals, constant evaluation, mutability and control-flow checks, unused-variable and unnecessary-`mut` warnings, and NEX-E-UNSUP-001 for every unimplemented feature;
  - NEX IR with a verifier, text and JSON output;
  - LLVM backend with overflow, division and shift checks; native builds through clang;
  - C runtime for printing, panics and program start-up.
- `nex` tool: `check`, `build`, `run`, `explain`, `tokens`, `ast`, `ir`, `llvm`, `symbols`, `type`, `version`, with JSON output.
- 36 registered diagnostic codes with explanations and examples; generated reference `ai/COMPILER_ERRORS.md`.
- Tests: lexer and parser unit tests, diagnostic fixtures, native run fixtures at `-O0` and `-O2`, compilation of every documentation example.
- Documentation: guides, language reference, compiler internals, CLI reference, and the `ai/` bundle for agents.
