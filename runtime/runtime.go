// Package runtime embeds the NEX runtime source so that the compiler binary
// is self-contained: `nex build` writes it next to the generated LLVM IR and
// compiles both with clang.
package runtime

import _ "embed"

// Source is the C source of the NEX runtime.
//
//go:embed c/nexrt.c
var Source string

// FileName is the name the runtime source is written under.
const FileName = "nexrt.c"
