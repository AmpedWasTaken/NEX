// Package semantic performs name resolution, type checking, constant
// evaluation and mutability checking on a parsed NEX file.
//
// The checker never accepts a construct it cannot fully check: syntax that
// the parser accepts but the compiler does not yet implement is reported as
// NEX-E-UNSUP-001.
package semantic

import (
	"go/constant"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/types"
)

// SymbolKind classifies symbols.
type SymbolKind int

const (
	SymFunc SymbolKind = iota
	SymConst
	SymLocal
	SymParam
	SymBuiltin
)

var symKindNames = [...]string{"function", "constant", "variable", "parameter", "builtin"}

func (k SymbolKind) String() string { return symKindNames[k] }

// Builtin identifies a built-in function.
type Builtin int

const (
	NotBuiltin Builtin = iota
	BuiltinPrint
	BuiltinPrintln
	BuiltinPanic
	BuiltinAssert
)

// Builtins maps the names of built-in functions to their identity. These
// are compiler intrinsics in v0.1; they will move to the standard library
// prelude when traits and modules are implemented.
var Builtins = map[string]Builtin{
	"print": BuiltinPrint, "println": BuiltinPrintln, "panic": BuiltinPanic, "assert": BuiltinAssert,
}

// BuiltinSignatures documents built-in functions for tools and `nex doc`.
var BuiltinSignatures = map[string]string{
	"print":   "fn print(value: T)  // T is str, bool, char, an integer or a float type",
	"println": "fn println(value: T)  // or println() for an empty line",
	"panic":   "fn panic(message: str) -> !",
	"assert":  "fn assert(condition: bool)  // or assert(condition, message: str)",
}

// Symbol is a named entity.
type Symbol struct {
	Kind      SymbolKind
	Name      string
	Type      types.Type
	Mutable   bool
	Pub       bool
	Ident     *ast.Ident     // declaring identifier; nil for builtins
	Fn        *ast.FnDecl    // for SymFunc
	ConstDecl *ast.ConstDecl // for SymConst
	Value     constant.Value // for SymConst, once evaluated
	Builtin   Builtin
	ID        int // unique within a function for locals and params

	used     bool
	assigned bool
}

// Function is a checked function.
type Function struct {
	Decl   *ast.FnDecl
	Sym    *Symbol
	Params []*Symbol
	Result types.Type
}

// Info is the result of checking a file. It is a side table keyed by AST
// nodes; the AST itself is not modified.
type Info struct {
	// Module is the module name: the `module` declaration, or "main".
	Module string
	// Types records the type of every checked expression.
	Types map[ast.Expr]types.Type
	// Values records compile-time constant values of expressions (literals,
	// references to constants, and constant-folded operations).
	Values map[ast.Expr]constant.Value
	// Defs maps declaring identifiers to their symbols.
	Defs map[*ast.Ident]*Symbol
	// Uses maps referring identifiers to their symbols.
	Uses map[*ast.Ident]*Symbol
	// Globals lists top-level symbols in declaration order.
	Globals []*Symbol
	// Funcs lists checked functions in declaration order.
	Funcs []*Function
	// Locals maps `let` statements and `for` loops to the symbol they bind.
	Locals map[ast.Node]*Symbol
	// Complete is true when the file has no errors, so that every node in
	// it has been fully checked and can be lowered.
	Complete bool
}

// Lookup returns the top-level symbol with the given name.
func (in *Info) Lookup(name string) *Symbol {
	for _, s := range in.Globals {
		if s.Name == name {
			return s
		}
	}
	return nil
}
