# Semantic analysis

Package `compiler/semantic`. Rules: [type-system.md](../specification/type-system.md). Tests: `tests/testdata/check/*.nex` and the diagnostic registry examples.

## Passes

1. **Collect** top-level declarations into the global scope. Duplicate names (NEX-E-NAME-002) and built-in names (NEX-E-NAME-005) are rejected; unsupported declarations (types, enums, traits, impls, `use`) are reported as NEX-E-UNSUP-001.
2. **Signatures**: resolve parameter and result types of every function.
3. **Constants**: evaluate each `const` lazily in dependency order; cycles are NEX-E-CONST-003.
4. **Bodies**: check each function body with block scopes, expected-type propagation, constant folding, mutability and control-flow checks.

Results are stored in `semantic.Info`: `Types` (expression → type), `Values` (expression → compile-time value), `Defs`/`Uses` (identifier → symbol), `Globals`, `Funcs`, `Locals`.

## Type inference

Inference is local and bidirectional: an expression is checked with the type its context expects (or none). Unsuffixed numeric literals take the expected type, defaulting to `i32` and `f64`. For a binary operator whose left operand is an unsuffixed literal and right operand is not, the right operand is checked first so `1 + x` takes `x`'s type.

## Constant folding

Expressions whose operands have compile-time values are folded with the run-time semantics (`consteval.go`), using arbitrary-precision arithmetic and then range checks. A fold that would panic is NEX-E-CONST-002. Float folds producing infinity or NaN are left to run time.

## Avoiding cascades

- Erroneous expressions get the `Invalid` type, which is compatible with everything and suppresses further errors.
- When a file has syntax errors, or a function's signature or body has errors, unused-variable and unnecessary-`mut` warnings are suppressed for it.
- Type parameters of (unsupported) generic functions resolve silently to `Invalid`.

## Warnings

NEX-W-NAME-001 for locals and parameters never read (unless the name starts with `_`); NEX-W-MUT-001 for `mut` bindings never assigned.
