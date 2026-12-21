# NEX IR

Package `compiler/ir`. Produced by `compiler/lower`; consumed by `compiler/backend/llvm`. Print it with `nex ir file.nex` or `nex ir file.nex --json`.

## Purpose

A typed, backend-independent representation that carries NEX semantics. LLVM is one consumer; the IR does not depend on it.

## Structure

- A **module** has a name and functions, and optionally an entry function (`main`).
- A **function** has parameters (registers), a result type, **local slots** (mutable storage, one per variable or temporary), and **basic blocks**. Block 0 is the entry.
- A **block** is a list of instructions ending in exactly one terminator.
- **Registers** (`%N`) are defined exactly once. Operands are registers or typed constants.
- Every instruction records its **source span**, used for panic locations and planned debug information.

Types: `void`, `bool`, `i8..i64`, `u8..u64` (integers carry signedness), `f32`, `f64`, `char`, `str`, and fixed arrays `[T; N]`.

## Instructions

| Instruction | Meaning |
|---|---|
| `%r = load $l` / `store $l, v` | read / write a local slot |
| `%r = add/sub/mul T x, y` | integer ops **trap on overflow** (wrap when built with `--overflow wrap`); float ops are IEEE |
| `%r = add.wrap/sub.wrap/mul.wrap T x, y` | integers only; wrap, never trap (`+%`, `-%`, `*%`, and the `for` loop increment, which cannot overflow) |
| `%r = div/rem T x, y` | integer ops **trap on division by zero and on MIN/-1** |
| `%r = and/or/xor T x, y` | bitwise / logical |
| `%r = shl/shr T x, y` | **trap if y ≥ bit width**; `shr` is arithmetic for signed types |
| `%r = eq/ne/lt/le/gt/ge T x, y` | comparison (signedness from `T`; floats ordered, `ne` unordered) |
| `%r = neg/not T x` | integer `neg` traps on overflow |
| `%r = itoi/itof/ftoi/ftof/btoi/ctoi/u8toc T x to U` | conversions; `ftoi` saturates, NaN → 0 |
| `%r = array [T; N] [v...]` | construct a fixed array by value |
| `%r = index.load $l, i` / `index.store $l, i, v` | bounds-checked array element access; index is `usize` (IR u64) |
| `[%r =] call @f(args)` | direct call |
| `print v` / `println [v]` | write a value's text to standard output |

Terminators: `ret [v]`, `jump bb`, `branch cond, bbThen, bbElse`, `panic msg` (aborts with a message and location), `unreachable`.

## Example

```nex
fn add(a: i32, b: i32) -> i32 {
    a + b
}

fn main() {
    println(add(1, 2))
}
```

`nex ir` prints:

```
module main

func @main.add(%0: i32 a, %1: i32 b) -> i32 {
  local $0.a: i32
  local $1.b: i32
bb0.entry:
    store $0.a, %0                               ; 1:8
    store $1.b, %1                               ; 1:16
    %2 = load $0.a                               ; 2:5
    %3 = load $1.b                               ; 2:9
    %4 = add i32 %2, %3                          ; 2:7
    ret %4                                       ; 3:1
}

func @main.main() -> void {
bb0.entry:
    %0 = call @main.add(i32 1, i32 2)            ; 6:13
    println %0                                   ; 6:5
    ret                                          ; 7:1
}
```

## Verification

`ir.Verify` checks that every block has a terminator, branch targets belong to the function, registers are defined once and before use is possible, operand and result types match each instruction, return values match the function's type, and calls match the callee's parameters. The verifier checks instruction order within blocks and register dominance on entry-reachable control-flow paths. It also checks that local accesses reference function-owned slots.

## Planned

Ownership annotations (moves and drops) for the borrow checker's results, aggregate types for structs and enums, debug information, and optimization passes ([optimization.md](optimization.md)).

## Optimization integration

The NEX optimizer tracks array construction and indexed operands in def-use
chains and cloning. Fixed-array locals remain in storage during NEX-level
scalar promotion and dead-store elimination: an indexed write only replaces
one element. Indexed reads and writes are conservatively considered trapping,
even when the result is unused. The LLVM backend can omit a bounds check
for an in-range constant index, but wrapping arithmetic never disables
bounds checks. The interpreter implements array value semantics using
immutable shared values and copying on indexed writes.
