# NEX benchmarks

The same small programs written in NEX, C, Rust, Go and JavaScript, built with each language's usual release settings, checked for identical output, and timed.

Latest results: [results/latest.md](results/latest.md) (summary in the main [README](../README.md#benchmarks)); raw data: [results/latest.json](results/latest.json).

## Running

```powershell
go run ./benchmarks/runner              # all benchmarks, 10 timed runs each
go run ./benchmarks/runner -runs 3      # quicker, noisier
go run ./benchmarks/runner -only fib,gcd -readme=false
go run ./benchmarks/runner -charts      # redraw charts and README from results/latest.json
```

The runner builds `nex` from the repository, finds the other toolchains on `PATH` (clang via `NEX_CLANG` or the usual LLVM locations), and skips any that are missing. It writes `results/latest.json`, `results/latest.md` and the charts (`results/nex-performance-matrix-{light,dark}.svg`, generated from the same data) and replaces the benchmark section of the main README unless `-readme=false` or `-only` is given. A filtered run writes to `results/partial/` instead, preserving the complete published results. It exits with an error if any program fails to build, crashes, or prints a different result.

## SVG dashboards

The compact benchmark matrix keeps every compiler in a fixed column. Each workload has an independent zero-based scale, exact times and explicit missing results. Green numbers indicate the minimum measured value in that row. The build section shows median compilation time and binary size across measured workloads. GitHub selects the matching light or dark version of the same graphic. The blue NEX and orange NEX wrapping variants match the project branding; other bars are neutral. All charts are generated deterministically from the JSON report and require no external fonts or assets.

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
| `printnum` | integer formatting and buffered output to a pipe | 3,000,000 lines (≈29 MB) |

Sources: `nex/`, `c/`, `rust/`, `go/<name>/`, `js/`.

In `printnum` every program buffers its output as a performance-aware programmer would: NEX's `println` is buffered by the runtime (line by line only on a terminal), C's stdio buffers when output is not a terminal, Rust uses `BufWriter`, Go `bufio.Writer` with `strconv.AppendUint`, and JavaScript writes 65,536 lines per `process.stdout.write`. There is no JavaScript `xorshift` because JavaScript numbers cannot represent 64-bit integers without `BigInt`, which would measure something else.

## Rules

1. **Same algorithm, same types, same operation order** in every language. No intrinsics, SIMD, threads, unsafe tricks or hand-unrolling. Each port reads like ordinary code in its language.
2. **Usual release settings:** NEX `nex build --release` (clang `-O2`), C `-O2`, Rust `-C opt-level=3` (what `cargo build --release` uses), Go `go build`. No `-march=native`, no LTO, no profile-guided optimization, no fast-math.
3. **Safety is part of the comparison.** By default NEX traps on integer overflow, division by zero and invalid shifts. It also runs as **NEX (unchecked)**, built with `--overflow wrap`, where `+`, `-` and `*` wrap (division and shift checks stay). C and Rust release builds do not check overflow, so each also runs as a **checked** variant: C with `-fsanitize=signed-integer-overflow,unsigned-integer-overflow,integer-divide-by-zero -fsanitize-trap=all`, Rust with `-C overflow-checks=on`. Go wraps silently; JavaScript uses doubles.
4. **Outputs must match.** Every program prints the same integers; a variant whose output differs is reported as `wrong-output` and excluded.
5. **Inputs are compile-time constants** in every language, because NEX 0.1 cannot read input yet. All compilers see the same constants; none of the kernels has a closed form an optimizer could substitute.

## Measurement

- One untimed verification run, then two untimed warm-up runs per program. (On Windows the first runs of a newly built executable are slowed by malware scanning, by up to ~150 ms.)
- Then `-runs` rounds; each round runs every program once, starting at a different program each round so that none always runs first.
- Reported: median wall-clock time of the process, including start-up (about 1–2 ms for native programs, ~30–40 ms for Node.js). Each benchmark runs for at least ~100 milliseconds, so start-up is a small part of it.
- Output goes to a pipe read by the runner, as when a program's output is redirected.
- All execution times are reported in absolute milliseconds. The detailed table includes the median, minimum, P95 (nearest rank) and standard deviation in milliseconds. Each workload uses its own zero-based chart scale; there is no cross-workload speed ranking.
- Build time is the wall-clock time of one build command, including the compiler's own start-up and linking; the Go build cache is pre-filled with the standard library so that only the benchmark is compiled. NEX compiles its C runtime once and caches the object file, like a standard library.

## Caveats

- These are **micro-benchmarks** of scalar code. They say how good the generated code is for loops, arithmetic and calls; apart from `printnum`, they say nothing about I/O, and nothing about memory allocation, data structures or concurrency, which NEX does not have yet.
- NEX and C (clang) share the LLVM backend, so differences between them come from the shape of the IR each front end produces and from NEX's checks. That shape can matter in either direction: on `mandelbrot` clang's SLP vectorizer packs two C variables into one SIMD register, which makes the C program about twice as slow (`-fno-slp-vectorize` removes the difference); NEX's IR does not trigger this. That is luck, not a NEX optimization.
- gcc sometimes wins by large margins on specific patterns (for example, it partially unrolls the recursion in `fib`).
- `printnum` measures each language's standard way of formatting and writing integers. NEX's runtime has a specialized integer formatter and writes its buffer straight to the file descriptor; Rust's `writeln!` and Go's `bufio` are general-purpose. C's result here reflects the Windows C runtime (UCRT), whose `printf` is slow; with glibc on Linux, expect C to be much closer.
- Results come from one machine. Expect different execution times on other CPUs and operating systems; run the suite yourself.
