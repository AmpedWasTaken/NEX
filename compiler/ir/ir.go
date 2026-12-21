// Package ir defines the NEX intermediate representation.
//
// NEX IR is a typed, control-flow-graph IR independent of any backend. A
// function has local slots (mutable storage, like stack variables), and a
// list of basic blocks. Each block holds instructions that define virtual
// registers, and ends in exactly one terminator.
//
// The IR carries NEX semantics, not machine semantics: for example, integer
// `add` traps on overflow and `div` traps on division by zero. Backends must
// implement these semantics exactly. Every instruction records the source
// span it came from, for panic locations and (later) debug information.
//
// The textual form is produced by WriteText and documented in docs/compiler/ir.md.
package ir

import (
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// TypeKind classifies IR types.
type TypeKind int

const (
	TVoid  TypeKind = iota // no value
	TBool                  // i1
	TInt                   // integer of Bits width; Signed selects signed semantics
	TFloat                 // IEEE 754 binary32 or binary64
	TChar                  // a Unicode scalar value, 32 bits
	TStr                   // an immutable UTF-8 string slice {pointer, length}
	TArray                 // fixed-size scalar array
)

// Type is an IR type.
type Type struct {
	Kind     TypeKind
	Bits     int
	Signed   bool
	ElemKind TypeKind // array element kind; Bits and Signed describe the element
	Len      int      // array length
}

// Common types.
var (
	Void = Type{Kind: TVoid}
	Bool = Type{Kind: TBool, Bits: 1}
	Char = Type{Kind: TChar, Bits: 32}
	Str  = Type{Kind: TStr}
	F32  = Type{Kind: TFloat, Bits: 32}
	F64  = Type{Kind: TFloat, Bits: 64}
)

// Int returns an integer type.
func Int(bits int, signed bool) Type { return Type{Kind: TInt, Bits: bits, Signed: signed} }

// Array constructs a fixed-size array of scalar elements.
func Array(elem Type, n int) Type {
	return Type{Kind: TArray, ElemKind: elem.Kind, Bits: elem.Bits, Signed: elem.Signed, Len: n}
}

func (t Type) Element() Type { return Type{Kind: t.ElemKind, Bits: t.Bits, Signed: t.Signed} }

func (t Type) String() string {
	switch t.Kind {
	case TArray:
		return "[" + t.Element().String() + "; " + itoa(t.Len) + "]"
	case TVoid:
		return "void"
	case TBool:
		return "bool"
	case TInt:
		if t.Signed {
			return "i" + itoa(t.Bits)
		}
		return "u" + itoa(t.Bits)
	case TFloat:
		return "f" + itoa(t.Bits)
	case TChar:
		return "char"
	case TStr:
		return "str"
	}
	return "?"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

// Value is an instruction operand: a register or a constant.
type Value interface {
	Type() Type
	isValue()
}

// Reg is a virtual register, defined exactly once.
type Reg struct {
	ID int
	T  Type
}

func (r *Reg) Type() Type { return r.T }
func (*Reg) isValue()     {}

// Const is a constant operand. Int holds the two's complement bit pattern
// for integer, char and bool constants; Float for floats; Str for strings.
type Const struct {
	T     Type
	Int   uint64
	Float float64
	Str   string
}

func (c *Const) Type() Type { return c.T }
func (*Const) isValue()     {}

// Local is a function-local storage slot.
type Local struct {
	ID   int
	Name string // source name, or "" for compiler temporaries
	T    Type
}

// Op is an instruction opcode.
type Op int

const (
	OpAdd Op = iota // integer ops trap on overflow
	OpSub
	OpMul
	OpAddWrap // two's complement wrapping; never traps
	OpSubWrap
	OpMulWrap
	OpDiv // traps on division by zero and signed overflow
	OpRem // traps on division by zero and signed overflow
	OpAnd
	OpOr
	OpXor
	OpShl // traps if the shift amount is >= the bit width
	OpShr // arithmetic for signed, logical for unsigned; traps like OpShl
	OpEq
	OpNe
	OpLt
	OpLe
	OpGt
	OpGe
	OpNeg // integer negation traps on overflow
	OpNot // logical not on bool, bitwise not on integers
)

var opNames = [...]string{"add", "sub", "mul", "add.wrap", "sub.wrap", "mul.wrap", "div", "rem", "and", "or", "xor", "shl", "shr",
	"eq", "ne", "lt", "le", "gt", "ge", "neg", "not"}

func (o Op) String() string { return opNames[o] }

// IsCompare reports whether o is a comparison.
func (o Op) IsCompare() bool { return o >= OpEq && o <= OpGe }

// Instr is a non-terminator instruction.
type Instr interface {
	Pos() source.Span
	isInstr()
}

// At carries an instruction's source span.
type At struct{ Span source.Span }

func (a *At) Pos() source.Span { return a.Span }

// Load reads a local: Dst = load Local.
type Load struct {
	At
	Dst   *Reg
	Local *Local
}

// Store writes a local: store Local, Val.
type Store struct {
	At
	Local *Local
	Val   Value
}

// Binary is Dst = Op X, Y. X and Y have the same type. For comparisons Dst
// is bool.
type Binary struct {
	At
	Dst  *Reg
	Op   Op
	X, Y Value
}

// Unary is Dst = Op X.
type Unary struct {
	At
	Dst *Reg
	Op  Op
	X   Value
}

// ConvKind selects the semantics of a conversion.
type ConvKind int

const (
	ConvIntToInt     ConvKind = iota // truncate or extend (by source signedness)
	ConvIntToFloat                   // round to nearest
	ConvFloatToInt                   // truncate toward zero, saturating; NaN -> 0
	ConvFloatToFloat                 // round to nearest
	ConvBoolToInt                    // false -> 0, true -> 1
	ConvCharToInt                    // the scalar value, then truncate or extend
	ConvU8ToChar                     // zero-extend
)

var convNames = [...]string{"itoi", "itof", "ftoi", "ftof", "btoi", "ctoi", "u8toc"}

func (k ConvKind) String() string { return convNames[k] }

// Conv is Dst = conv Kind X to Dst.T.
type Conv struct {
	At
	Dst  *Reg
	Kind ConvKind
	X    Value
}

// Call calls a function in the same module. Dst is nil for void results.
type Call struct {
	At
	Dst  *Reg
	Func *Func
	Args []Value
}

// Print writes a value's textual form to standard output.
type Print struct {
	At
	Val     Value // nil prints nothing (used with Newline for println())
	Newline bool
}

// ArrayMake constructs an array value in element order.
type ArrayMake struct {
	At
	Dst   *Reg
	Elems []Value
}

// IndexLoad and IndexStore access array storage with mandatory bounds checks.
type IndexLoad struct {
	At
	Dst   *Reg
	Local *Local
	Index Value
}
type IndexStore struct {
	At
	Local      *Local
	Index, Val Value
}

func (*ArrayMake) isInstr()  {}
func (*IndexLoad) isInstr()  {}
func (*IndexStore) isInstr() {}

func (*Load) isInstr()   {}
func (*Store) isInstr()  {}
func (*Binary) isInstr() {}
func (*Unary) isInstr()  {}
func (*Conv) isInstr()   {}
func (*Call) isInstr()   {}
func (*Print) isInstr()  {}

// Term is a block terminator.
type Term interface {
	Pos() source.Span
	isTerm()
}

// Ret returns from the function. Val is nil in void functions.
type Ret struct {
	At
	Val Value
}

// Jump transfers control unconditionally.
type Jump struct {
	At
	Target *Block
}

// Branch transfers control on a bool condition.
type Branch struct {
	At
	Cond       Value
	Then, Else *Block
}

// Panic aborts the program with a message (a str value) and the source
// location in At.
type Panic struct {
	At
	Msg Value
}

// Unreachable marks a point that control can never reach.
type Unreachable struct{ At }

func (*Ret) isTerm()         {}
func (*Jump) isTerm()        {}
func (*Branch) isTerm()      {}
func (*Panic) isTerm()       {}
func (*Unreachable) isTerm() {}

// Block is a basic block.
type Block struct {
	ID     int
	Label  string // a hint for readers, e.g. "if.then"
	Instrs []Instr
	Term   Term
}

// Param is a function parameter, available as a register in the entry block.
type Param struct {
	Name string
	Reg  *Reg
}

// Func is an IR function.
type Func struct {
	Name   string // qualified name, e.g. "main.add"
	Params []*Param
	Result Type
	Locals []*Local
	Blocks []*Block // Blocks[0] is the entry block
	Span   source.Span

	nextReg int
}

// Module is a compilation unit.
type Module struct {
	Name  string
	File  *source.File
	Funcs []*Func
	Entry *Func // the program entry point (`main`), or nil for libraries
}

// NewReg allocates a fresh register.
func (f *Func) NewReg(t Type) *Reg {
	r := &Reg{ID: f.nextReg, T: t}
	f.nextReg++
	return r
}

// NewLocal allocates a local slot.
func (f *Func) NewLocal(name string, t Type) *Local {
	l := &Local{ID: len(f.Locals), Name: name, T: t}
	f.Locals = append(f.Locals, l)
	return l
}

// NewBlock appends a new block.
func (f *Func) NewBlock(label string) *Block {
	b := &Block{ID: len(f.Blocks), Label: label}
	f.Blocks = append(f.Blocks, b)
	return b
}
