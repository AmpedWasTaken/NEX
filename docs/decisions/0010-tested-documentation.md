# ADR 0010: Documentation examples are compiled by the test suite

Status: accepted (2026-12-19)

## Decision

All NEX code blocks in Markdown files are compiled by `tests/docs_test.go`, following the info-string conventions in docs/specification/compatibility.md. Generated references are checked for staleness. Planned features are documented with `planned`/`unsupported` blocks under a visible status banner.

## Consequences

A pull request that breaks an example, or implements a feature without updating its documentation, fails CI.
