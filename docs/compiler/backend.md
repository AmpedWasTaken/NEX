# Backend

Packages `compiler/backend/llvm` (IR → LLVM IR text) and `compiler/backend/toolchain` (clang invocation). Decision: [ADR 0002](../decisions/0002-llvm-via-textual-ir.md).

## Requirements

- LLVM/clang **15 or newer** (opaque pointers). Tested with clang 23.1.7 on x86-64 Windows.
- clang is found via `NEX_CLANG`, then `PATH`, then the platform's default LLVM location (`C:\Program Files\LLVM\bin\clang.exe` on Windows).
- On Windows clang links with the MSVC toolchain and Windows SDK (installed with Visual Studio or its Build Tools).

## Code generation

| NEX IR | LLVM |
|---|---|
| `bool`, `iN`/`uN`, `char`, `f32`, `f64` | `i1`, `iN`, `i32`, `float`, `double` |
| `str` | `{ ptr, i64 }` (pointer to UTF-8 bytes, length) |
| local slot | `alloca` in the entry block |
| checked `add/sub/mul` | `llvm.{s,u}{add,sub,mul}.with.overflow` + branch to a panic block; plain `add/sub/mul` with `--overflow wrap` |
| `add.wrap/sub.wrap/mul.wrap` | plain `add/sub/mul` |
| `div/rem` | compare divisor with 0 (and `MIN`/`-1` for signed) + branch, then `sdiv/udiv/srem/urem` |
| `shl/shr` | `icmp uge amount, bits` + branch, then `shl/ashr/lshr` |
| `ftoi` | `llvm.fptosi.sat` / `llvm.fptoui.sat` |
| `print` | calls into the runtime (`nex_print_*`) |
| `panic` | `call nex_panic(msg, len, file, len, line, col)` + `unreachable` |

All NEX functions are `internal`; their symbols are `"<module>.<name>"`. The backend adds `define void @nex_user_main()` calling `main.main`; the runtime's C `main` calls it. String constants are private globals.

## Runtime

`runtime/c/nexrt.c` (embedded in the compiler) provides start-up, panics (exit status 101) and printing. Output bypasses C stdio: the runtime formats integers itself and keeps a 64 KiB buffer that it writes to file descriptor 1 when full, at exit, before a panic message, and after every line when standard output is a terminal. Floats print in the shortest form that reads back exactly, found in at most three `snprintf` attempts. On Windows standard output and error are in binary mode so programs print `\n`, not `\r\n`, on every platform. The runtime is compiled once per clang version and target and cached (`NEX_CACHE_DIR`). See [ADR 0005](../decisions/0005-c-runtime.md).

## Targets

`--target <triple>` is passed to both the `.ll` file and clang. Only the host target is tested in 0.1. `isize`/`usize` are 64-bit; 32-bit targets are not supported.

## Debug information

`-g` currently adds debug information for the runtime only. Generating DWARF/CodeView for NEX code from IR source spans is planned.
