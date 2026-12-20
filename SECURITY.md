# Security policy

NEX is an early prototype and is **not suitable for security-sensitive production use**. Its memory-safety guarantees are not implemented yet (see [STATUS.md](STATUS.md)).

## Reporting a vulnerability

Please report security problems privately through GitHub's "Report a vulnerability" (Security → Advisories) on https://github.com/AmpedWasTaken/NEX, not in public issues. Include a minimal program or steps to reproduce.

Relevant issues include:

- the compiler accepting a program that it should reject in a way that leads to unsafe behavior (for example, missing overflow checks in generated code);
- the compiler crashing, hanging or using unbounded resources on some input;
- the compiler or `nex run` executing anything other than clang and the program being built.

## Current guarantees (0.1)

- Integer overflow, division by zero and out-of-range shifts are checked at run time in all build modes, unless the program uses the wrapping operators `+%`, `-%`, `*%` or is built with `--overflow wrap` (division and shift checks remain).
- NEX 0.1 programs cannot allocate memory, use pointers or call foreign code, so they cannot cause memory errors through NEX code. The C runtime is small and reviewed by hand.

## Supported versions

Only the latest commit on `main` is supported.
