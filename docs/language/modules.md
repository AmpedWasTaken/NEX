# Modules

Language version: 0.1. Status: `module` declarations are parsed and name the module; `use` is **planned** (NEX-E-UNSUP-001).

```nex
module geometry

pub fn area(w: f64, h: f64) -> f64 {
    w * h
}
```

```nex unsupported
use crypto.jwt
```

The module name prefixes the symbols of the file (`geometry.area` in `nex symbols` and in generated code). A file without `module` is module `main`. Planned: one module per directory, `use` imports by path, `pub` controls visibility, packages declared in `nex.toml`.
