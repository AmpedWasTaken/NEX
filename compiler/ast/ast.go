// Package ast defines the NEX abstract syntax tree.
//
// Every node records the byte span of the source it was parsed from. The
// tree is produced by package parser and is not modified by later phases;
// semantic information is kept in side tables (see package semantic).
package ast

import (
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
)

// Node is any AST node.
type Node interface {
	Span() source.Span
}

// Base carries a node's span. It is embedded in every node.
type Base struct {
	Sp source.Span `json:"-"`
}

// Span returns the node's source span.
func (b *Base) Span() source.Span { return b.Sp }

// File is one parsed source file.
type File struct {
	Base
	Module *ModuleDecl // nil if the file has no module declaration
	Decls  []Decl
}

// Ident is an identifier occurrence.
type Ident struct {
	Base
	Name string
}

// ---------------------------------------------------------------------------
// Declarations

// Decl is a top-level declaration.
type Decl interface {
	Node
	declNode()
}

// ModuleDecl is `module a.b`.
type ModuleDecl struct {
	Base
	Path []*Ident
}

// UseDecl is `use a.b.c` or `use a.b.c as d`.
type UseDecl struct {
	Base
	Pub   bool
	Path  []*Ident
	Alias *Ident
}

// GenericParam is a type parameter `T` or `T: Bound + Bound`.
type GenericParam struct {
	Base
	Name   *Ident
	Bounds []TypeExpr
}

// SelfKind describes a method receiver.
type SelfKind int

const (
	NoSelf     SelfKind = iota
	SelfValue           // self
	SelfMutVal          // mut self
	SelfRef             // &self
	SelfMutRef          // &mut self
)

// Param is a function parameter.
type Param struct {
	Base
	Mut  bool
	Name *Ident
	Type TypeExpr
}

// FnDecl is a function declaration. Body is nil for trait method
// signatures without a default body.
type FnDecl struct {
	Base
	Doc      string
	Pub      bool
	Unsafe   bool
	Name     *Ident
	Generics []*GenericParam
	Self     SelfKind
	SelfSpan source.Span
	Params   []*Param
	Result   TypeExpr // nil means `()`
	Body     *Block
}

// Field is a struct field declaration `name: Type`.
type Field struct {
	Base
	Doc  string
	Pub  bool
	Name *Ident
	Type TypeExpr
}

// TypeDecl is `type Name<T> = Type`. When Type is a *StructType the
// declaration introduces a new nominal struct type; otherwise it is an
// alias.
type TypeDecl struct {
	Base
	Doc      string
	Pub      bool
	Name     *Ident
	Generics []*GenericParam
	Type     TypeExpr
}

// Variant is one enum variant: `Name`, `Name(T, U)` or `Name { f: T }`.
type Variant struct {
	Base
	Doc    string
	Name   *Ident
	Tuple  []TypeExpr // for Name(T, U)
	Fields []*Field   // for Name { f: T }
	Struct bool       // true when written with braces
}

// EnumDecl is `enum Name<T> { Variants }`.
type EnumDecl struct {
	Base
	Doc      string
	Pub      bool
	Name     *Ident
	Generics []*GenericParam
	Variants []*Variant
}

// TraitDecl is `trait Name<T> { fn ... }`.
type TraitDecl struct {
	Base
	Doc      string
	Pub      bool
	Name     *Ident
	Generics []*GenericParam
	Methods  []*FnDecl
}

// ImplDecl is `impl<T> Trait for Type { ... }` or `impl Type { ... }`.
type ImplDecl struct {
	Base
	Generics []*GenericParam
	Trait    TypeExpr // nil for inherent impls
	Type     TypeExpr
	Methods  []*FnDecl
}

// ConstDecl is `const NAME: Type = value`.
type ConstDecl struct {
	Base
	Doc   string
	Pub   bool
	Name  *Ident
	Type  TypeExpr // may be nil
	Value Expr
}

// BadDecl marks a declaration that failed to parse.
type BadDecl struct{ Base }

func (*UseDecl) declNode()    {}
func (*FnDecl) declNode()     {}
func (*TypeDecl) declNode()   {}
func (*EnumDecl) declNode()   {}
func (*TraitDecl) declNode()  {}
func (*ImplDecl) declNode()   {}
func (*ConstDecl) declNode()  {}
func (*BadDecl) declNode()    {}
func (*ModuleDecl) declNode() {}

// ---------------------------------------------------------------------------
// Type expressions

// TypeExpr is a syntactic type.
type TypeExpr interface {
	Node
	typeNode()
}

// NamedType is a possibly qualified, possibly generic type name:
// `i32`, `Result<User, Error>`, `crypto.Key`.
type NamedType struct {
	Base
	Path []*Ident
	Args []TypeExpr
}

// SelfType is `Self`.
type SelfType struct{ Base }

// RefType is `&T` or `&mut T`.
type RefType struct {
	Base
	Mut  bool
	Elem TypeExpr
}

// ArrayType is `[T; N]`.
type ArrayType struct {
	Base
	Elem TypeExpr
	Len  Expr
}

// SliceType is `[T]`.
type SliceType struct {
	Base
	Elem TypeExpr
}

// TupleType is `()` (the unit type) or `(A, B, ...)`.
type TupleType struct {
	Base
	Elems []TypeExpr
}

// FnType is `fn(A, B) -> C`.
type FnType struct {
	Base
	Params []TypeExpr
	Result TypeExpr // nil means `()`
}

// StructType is the body `{ field: T ... }` of a struct type declaration.
type StructType struct {
	Base
	Fields []*Field
}

// BadType marks a type that failed to parse.
type BadType struct{ Base }

func (*NamedType) typeNode()  {}
func (*SelfType) typeNode()   {}
func (*RefType) typeNode()    {}
func (*ArrayType) typeNode()  {}
func (*SliceType) typeNode()  {}
func (*TupleType) typeNode()  {}
func (*FnType) typeNode()     {}
func (*StructType) typeNode() {}
func (*BadType) typeNode()    {}

// ---------------------------------------------------------------------------
// Statements

// Stmt is a statement inside a block.
type Stmt interface {
	Node
	stmtNode()
}

// LetStmt is `let [mut] name[: Type] = value`.
type LetStmt struct {
	Base
	Mut   bool
	Name  *Ident
	Type  TypeExpr // may be nil
	Value Expr     // may be nil (rejected by the checker in v0.1)
}

// AssignStmt is `target op value` where op is `=` or a compound operator.
type AssignStmt struct {
	Base
	Target Expr
	Op     token.Kind
	OpSpan source.Span
	Value  Expr
}

// ExprStmt is an expression evaluated for its effect.
type ExprStmt struct {
	Base
	X    Expr
	Semi bool // followed by an explicit `;`
}

func (*LetStmt) stmtNode()    {}
func (*AssignStmt) stmtNode() {}
func (*ExprStmt) stmtNode()   {}

// ---------------------------------------------------------------------------
// Expressions

// Expr is an expression.
type Expr interface {
	Node
	exprNode()
}

// IdentExpr is a name used as an expression.
type IdentExpr struct {
	Base
	Name *Ident
}

// IntLit is an integer literal. Text is the source spelling.
type IntLit struct {
	Base
	Text string
}

// FloatLit is a floating-point literal.
type FloatLit struct {
	Base
	Text string
}

// StringLit is a string literal; Value is decoded.
type StringLit struct {
	Base
	Text  string
	Value string
}

// CharLit is a character literal; Value is decoded.
type CharLit struct {
	Base
	Text  string
	Value rune
}

// BoolLit is `true` or `false`.
type BoolLit struct {
	Base
	Value bool
}

// UnitLit is `()`.
type UnitLit struct{ Base }

// SelfExpr is `self`.
type SelfExpr struct{ Base }

// ParenExpr is `(x)`.
type ParenExpr struct {
	Base
	X Expr
}

// TupleExpr is `(a, b, ...)` with at least two elements, or `(a,)`.
type TupleExpr struct {
	Base
	Elems []Expr
}

// UnaryExpr is `-x`, `!x`, `*x`.
type UnaryExpr struct {
	Base
	Op token.Kind
	X  Expr
}

// RefExpr is `&x` or `&mut x`.
type RefExpr struct {
	Base
	Mut bool
	X   Expr
}

// BinaryExpr is `x op y`.
type BinaryExpr struct {
	Base
	Op     token.Kind
	OpSpan source.Span
	X, Y   Expr
}

// CastExpr is `x as T`.
type CastExpr struct {
	Base
	X    Expr
	Type TypeExpr
}

// RangeExpr is `lo..hi` or `lo..=hi`. Either bound may be nil.
type RangeExpr struct {
	Base
	Lo, Hi    Expr
	Inclusive bool
}

// CallExpr is `f(args)`.
type CallExpr struct {
	Base
	Fun  Expr
	Args []Expr
}

// FieldExpr is `x.name`. It also represents qualified paths such as
// `String.from` and enum variants such as `Shape.Circle`.
type FieldExpr struct {
	Base
	X    Expr
	Name *Ident
}

// IndexExpr is `x[i]`.
type IndexExpr struct {
	Base
	X, Index Expr
}

// TryExpr is `x?`.
type TryExpr struct {
	Base
	X Expr
}

// FieldInit is `name: value` or the shorthand `name` in a struct literal.
type FieldInit struct {
	Base
	Name  *Ident
	Value Expr // nil for shorthand
}

// StructLit is `Path { field: value, ... }`.
type StructLit struct {
	Base
	Type   Expr // an IdentExpr or FieldExpr path
	Fields []*FieldInit
}

// ArrayLit is `[a, b, c]`.
type ArrayLit struct {
	Base
	Elems []Expr
}

// Block is `{ stmts; tail }`. Tail is the final expression without a
// trailing `;`, whose value is the block's value; it may be nil.
type Block struct {
	Base
	Stmts []Stmt
	Tail  Expr
}

// IfExpr is `if cond { } else ...`. Else is nil, a *Block, or an *IfExpr.
type IfExpr struct {
	Base
	Cond Expr
	Then *Block
	Else Expr
}

// WhileExpr is `while cond { }`.
type WhileExpr struct {
	Base
	Cond Expr
	Body *Block
}

// LoopExpr is `loop { }`.
type LoopExpr struct {
	Base
	Body *Block
}

// ForExpr is `for pattern in iter { }`.
type ForExpr struct {
	Base
	Pattern Pattern
	Iter    Expr
	Body    *Block
}

// MatchArm is `pattern [if guard] => body`.
type MatchArm struct {
	Base
	Pattern Pattern
	Guard   Expr
	Body    Expr
}

// MatchExpr is `match x { arms }`.
type MatchExpr struct {
	Base
	X    Expr
	Arms []*MatchArm
}

// ClosureParam is a closure parameter with an optional type.
type ClosureParam struct {
	Base
	Name *Ident
	Type TypeExpr
}

// ClosureExpr is `|a, b| body` or `|a: T| -> R { body }`.
type ClosureExpr struct {
	Base
	Params []*ClosureParam
	Result TypeExpr
	Body   Expr
}

// ReturnExpr is `return [x]`.
type ReturnExpr struct {
	Base
	X Expr
}

// BreakExpr is `break [x]`.
type BreakExpr struct {
	Base
	X Expr
}

// ContinueExpr is `continue`.
type ContinueExpr struct{ Base }

// UnsafeExpr is `unsafe { }`.
type UnsafeExpr struct {
	Base
	Body *Block
}

// BadExpr marks an expression that failed to parse.
type BadExpr struct{ Base }

func (*IdentExpr) exprNode()    {}
func (*IntLit) exprNode()       {}
func (*FloatLit) exprNode()     {}
func (*StringLit) exprNode()    {}
func (*CharLit) exprNode()      {}
func (*BoolLit) exprNode()      {}
func (*UnitLit) exprNode()      {}
func (*SelfExpr) exprNode()     {}
func (*ParenExpr) exprNode()    {}
func (*TupleExpr) exprNode()    {}
func (*UnaryExpr) exprNode()    {}
func (*RefExpr) exprNode()      {}
func (*BinaryExpr) exprNode()   {}
func (*CastExpr) exprNode()     {}
func (*RangeExpr) exprNode()    {}
func (*CallExpr) exprNode()     {}
func (*FieldExpr) exprNode()    {}
func (*IndexExpr) exprNode()    {}
func (*TryExpr) exprNode()      {}
func (*StructLit) exprNode()    {}
func (*ArrayLit) exprNode()     {}
func (*Block) exprNode()        {}
func (*IfExpr) exprNode()       {}
func (*WhileExpr) exprNode()    {}
func (*LoopExpr) exprNode()     {}
func (*ForExpr) exprNode()      {}
func (*MatchExpr) exprNode()    {}
func (*ClosureExpr) exprNode()  {}
func (*ReturnExpr) exprNode()   {}
func (*BreakExpr) exprNode()    {}
func (*ContinueExpr) exprNode() {}
func (*UnsafeExpr) exprNode()   {}
func (*BadExpr) exprNode()      {}

// ---------------------------------------------------------------------------
// Patterns

// Pattern is a pattern in `match`, `for` and (later) `let`.
type Pattern interface {
	Node
	patternNode()
}

// WildcardPat is `_`.
type WildcardPat struct{ Base }

// BindingPat is `name` or `mut name`. A bare name that resolves to a unit
// enum variant is treated as a variant pattern by the checker.
type BindingPat struct {
	Base
	Mut  bool
	Name *Ident
}

// LiteralPat is a literal, optionally negated: `1`, `-1`, `"a"`, `true`.
type LiteralPat struct {
	Base
	Value Expr
}

// RangePat is `lo..=hi` over literals.
type RangePat struct {
	Base
	Lo, Hi    Expr
	Inclusive bool
}

// VariantPat is `Path(p1, p2)` or a qualified unit variant `Shape.Empty`.
type VariantPat struct {
	Base
	Path    []*Ident
	Args    []Pattern
	HasArgs bool
}

// FieldPat is `name: pattern` or shorthand `name` in a struct pattern.
type FieldPat struct {
	Base
	Name    *Ident
	Pattern Pattern // nil for shorthand
}

// StructPat is `Path { field: pattern, .. }`.
type StructPat struct {
	Base
	Path   []*Ident
	Fields []*FieldPat
	Rest   bool
}

// TuplePat is `(p1, p2)`.
type TuplePat struct {
	Base
	Elems []Pattern
}

// OrPat is `p1 | p2`.
type OrPat struct {
	Base
	Alts []Pattern
}

// BadPat marks a pattern that failed to parse.
type BadPat struct{ Base }

func (*WildcardPat) patternNode() {}
func (*BindingPat) patternNode()  {}
func (*LiteralPat) patternNode()  {}
func (*RangePat) patternNode()    {}
func (*VariantPat) patternNode()  {}
func (*StructPat) patternNode()   {}
func (*TuplePat) patternNode()    {}
func (*OrPat) patternNode()       {}
func (*BadPat) patternNode()      {}
