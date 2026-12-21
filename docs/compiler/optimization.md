# Optimization

The front end folds constant expressions with full NEX semantics. The NEX IR
optimizer then runs before LLVM emission when a level above zero is selected.
Every pass is checked by the IR verifier, including SSA dominance and phi
edges. The reference interpreter supports differential testing of programs
before and after optimization, including panics and their locations.

## Pipelines

O0 runs no NEX passes. O1 promotes scalar slots, propagates constants, and
removes unreachable and dead code. O2 adds interprocedural propagation,
tail recursion, inlining, common subexpression elimination, range analysis
and loop-invariant code motion. O3 repeats the interprocedural and simplification
passes. The exact ordered lists are in
[compiler/optimize/pipeline.go](../../compiler/optimize/pipeline.go).

The compiler uses the selected NEX level and then clang -O0, -O1 or -O2;
NEX -O3 currently uses clang -O2. The CLI inspection commands `nex ir`
and `nex llvm` accept `-O`, `--passes`, `--disable`, and `--overflow`
to inspect the effect of passes.

## Safety and arrays

Range analysis records safety facts for arithmetic, division and shifts.
The backend elides a check only when its proof permits it. The interpreter
detects incorrect safety facts when executed. Fixed-array locals remain in
storage for NEX scalar promotion; indexed writes are partial modifications.
Indexed accesses remain potentially trapping operations at every optimization
level and in both overflow modes. LLVM emission omits bounds checks for
constant in-range indexes. General range-based bounds-check elimination is
not implemented.

The native fixtures run at NEX O0–O3, and differential tests run every fixture
through the interpreter at all four levels. Published benchmark data predates
the optimizer; these tests establish behavior, not a new speedup claim.
