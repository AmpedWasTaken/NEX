# NEX benchmarks

The same small programs written in NEX, C, Rust, Go and JavaScript, built with each language's usual release settings, checked for identical output, and timed.

Latest results: [results/latest.md](results/latest.md) (summary in the main [README](../README.md#benchmarks)); raw data: [results/latest.json](results/latest.json).

## Running

```powershell
go run ./benchmarks/runner              # all benchmarks, 10 timed runs each
go run ./benchmarks/runner -runs 3      # quicker, noisier
go run ./benchmarks/runner -only fib,gcd -readme=false
```

The runner builds `nex` from the repository, finds the other toolchains on `PATH` (clang via `NEX_CLANG` or the usual LLVM locations), and skips any that are missing. It writes `results/latest.json` and `results/latest.md` and replaces the benchmark section of the main README unless `-readme=false` or `-only` is given. It exits with an error if any program fails to build, crashes, or prints a different result.

## The benchmarks

| Name | What it stresses | Size |
|---|---|---|
| `fib` | function calls (naive recursion) | fib(40) |
| `collatz` | 64-bit division, unpredictable branches | starts below 3,000,000 |
| `primes` | 32-bit remainder in a short inner loop | trial division below 2,000,000 |
| `mandelbrot` | dependent floating-point multiply/add | 1200 × 1200, 500 iterations |
| `xorshift` | shifts and xor on 64-bit integers | 500,000,000 steps |
| `gcd` | remainder, small loops, a call per pair | 3000 × 3000 pairs |
| `modhash` | checked 64-bit multiply and add, modulo by a constant | 300,000,000 steps |
| `leibniz` | a long chain of dependent float additions with division | 400,000,000 terms |

Sources: `nex/`, `c/`, `rust/`, `go/<name>/`, `js/`. There is no JavaScript `xorshift` because JavaScript numbers cannot represent 64-bit integers without `BigInt`, which would measure something else.

## Rules

1. **Same algorithm, same types, same operation order** in every language. No intrinsics, SIMD, threads, unsafe tricks or hand-unrolling. Each port reads like ordinary code in its language.
2. **Usual release settings:** NEX `nex build --release` (clang `-O2`), C `-O2`, Rust `-C opt-level=3` (what `cargo build --release` uses), Go `go build`. No `-march=native`, no LTO, no profile-guided optimization, no fast-math.
3. **Safety is part of the comparison.** NEX always traps on integer overflow, division by zero and invalid shifts. C and Rust release builds do not check overflow, so each also runs as a **checked** variant: C with `-fsanitize=signed-integer-overflow,unsigned-integer-overflow,integer-divide-by-zero -fsanitize-trap=all`, Rust with `-C overflow-checks=on`. Go wraps silently; JavaScript uses doubles.
4. **Outputs must match.** Every program prints the same integers; a variant whose output differs is reported as `wrong-output` and excluded.
5. **Inputs are compile-time constants** in every language, because NEX 0.1 cannot read input yet. All compilers see the same constants; none of the kernels has a closed form an optimizer could substitute.

## Measurement

- One untimed verification run, then two untimed warm-up runs per program. (On Windows the first runs of a newly built executable are slowed by malware scanning, by up to ~150 ms.)
- Then `-runs` rounds; each round runs every program once, starting at a different program each round so that none always runs first.
- Reported: median wall-clock time of the process, including start-up (about 1–2 ms for native programs, ~30–40 ms for Node.js). Each benchmark runs for hundreds of milliseconds, so start-up is a small part of it.
- Ratios are relative to the **fastest** program on that benchmark. The summary row is the geometric mean of those ratios.
- Build time is the wall-clock time of one build command, including the compiler's own start-up and linking; the Go build cache is pre-filled with the standard library so that only the benchmark is compiled. NEX's time includes compiling its C runtime each time.

## Caveats

- These are **micro-benchmarks** of scalar code. They say how good the generated code is for loops, arithmetic and calls; they say nothing about memory allocation, data structures, I/O or concurrency, which NEX does not have yet.
- NEX and C (clang) share the LLVM backend, so differences between them come from the shape of the IR each front end produces and from NEX's checks. That shape can matter in either direction: on `mandelbrot` clang's SLP vectorizer packs two C variables into one SIMD register, which makes the C program about twice as slow (`-fno-slp-vectorize` removes the difference); NEX's IR does not trigger this. That is luck, not a NEX optimization.
- gcc sometimes wins by large margins on specific patterns (for example, it partially unrolls the recursion in `fib`).
- Results come from one machine. Expect different ratios on other CPUs and operating systems; run the suite yourself.
