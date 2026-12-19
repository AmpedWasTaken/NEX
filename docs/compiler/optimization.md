# Optimization

Status: NEX IR has **no optimization passes yet**. All optimization in 0.1 is done by LLVM, selected with `-O0` (default for `nex build`), `-O1`, `-O2` (`--release`) or `-O3`.

The front end folds constant expressions (with full NEX semantics) during checking, which removes constant arithmetic before IR is built.

Local variables are IR slots, lowered to LLVM `alloca`s; LLVM's `mem2reg`/SROA promote them to registers at `-O1` and above.

Planned IR passes (milestone M8): slot promotion, dead-block elimination, overflow-check elimination from range facts, bounds-check elimination, and inlining of small functions. Each pass must preserve the IR semantics in [ir.md](ir.md), including traps; the native test suite runs every program at `-O0` and `-O2` and requires identical behavior.
