# Project structure

Status: in 0.1 a NEX program is **a single `.nex` file**. Packages, `nex.toml` and `nex new` are planned (milestone M6 in [ROADMAP.md](../../ROADMAP.md)).

## A source file

```nex
module app

const VERSION = "0.1"

fn main() {
    println(VERSION)
}
```

```output
0.1
```

A file contains an optional `module` declaration first, then declarations (`fn` and `const` in 0.1) in any order. Files use UTF-8 and the `.nex` extension.

`nex check` accepts several files or directories and checks every `.nex` file, but each file is checked on its own: files cannot refer to each other yet.

## Planned layout

```
my_app/
  nex.toml          package manifest
  nex.lock          resolved dependencies
  src/
    main.nex        module main
    users/
      users.nex     module users
  tests/
```
