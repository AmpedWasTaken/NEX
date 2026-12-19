# Hello, World

Create `hello.nex`:

```nex
fn main() {
    println("Hello from NEX")
}
```

```output
Hello from NEX
```

Run it:

```powershell
nex run hello.nex
```

Or build an executable and run that:

```powershell
nex build hello.nex -o hello.exe
./hello.exe
```

## What happened

- `fn main()` declares the entry point. It takes no arguments and returns nothing.
- `println` is a built-in that prints its argument followed by a newline. `print` prints without the newline; `println()` prints just a newline.
- No semicolon is needed: a line break ends the statement.

`nex build` type-checks the file, lowers it to NEX IR, generates LLVM IR, and calls clang to produce a native executable linked with the small NEX runtime. Use `--release` (or `-O 2`) for an optimized build.

Look inside with `nex tokens hello.nex`, `nex ast hello.nex`, `nex ir hello.nex` and `nex llvm hello.nex`.
