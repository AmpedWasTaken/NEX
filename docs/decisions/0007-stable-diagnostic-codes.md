# ADR 0007: Stable diagnostic codes with JSON output

Status: accepted (2026-12-19)

## Decision

Every diagnostic has a code `NEX-<E|W>-<AREA>-<NNN>` registered in `compiler/diagnostics/codes.go` with a title, an explanation, and example programs. Reporting an unregistered code panics. Codes are never reused. Every command that reports diagnostics supports `--json` with the format in docs/ai/diagnostics-format.md. `nex explain CODE` prints the registry entry; `ai/COMPILER_ERRORS.md` is generated from it.

## Consequences

Agents can match on codes instead of message text, which may be improved freely. Tests check that each code's examples behave as documented and that each code is produced by some test.
