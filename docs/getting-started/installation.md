# Installation

Status: NEX is built from source. There are no binary releases yet.

## Requirements

| Tool | Version | Used for |
|---|---|---|
| Go | 1.22 or newer | building the compiler |
| LLVM/clang | 15 or newer | `nex build` and `nex run` only |
| Windows: MSVC linker and Windows SDK | Visual Studio 2019+ or Build Tools | linking on Windows |

`nex check` and all introspection commands work without clang.

## Build the compiler

```powershell
git clone https://github.com/AmpedWasTaken/NEX
cd NEX
go build -o nex.exe ./cmd/nex
```

On Linux and macOS use `go build -o nex ./cmd/nex`. Put the binary on your `PATH`, or run it from the repository.

## Install clang

- Windows: `winget install LLVM.LLVM` (installs to `C:\Program Files\LLVM`, which `nex` finds automatically).
- Debian/Ubuntu: `sudo apt install clang`.
- macOS: `xcode-select --install`, or `brew install llvm`.

Set `NEX_CLANG` to the full path of a clang executable to override the search.

## Check the installation

```powershell
./nex version
./nex run examples/hello.nex
```

The second command prints `Hello from NEX`. If clang is missing, it fails with NEX-E-BUILD-001 and says how to install it.

## Run the test suite

```powershell
go test ./...
```

Tests that compile native executables are skipped when clang is not found.
