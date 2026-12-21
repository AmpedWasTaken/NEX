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
	"strings"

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

// Safety records run-time checks that the optimizer has proven can never
// fail for an instruction. A backend must not emit a check whose bit is set,
// and may tell its own optimizer that the condition holds (LLVM nuw/nsw,
// for example). Lowering never sets these bits; only a pass that can prove
// the condition does (see compiler/optimize), and it records why in its
// report. A wrong bit is a miscompilation, so passes set them only from
// sound facts: constant operands or proven value ranges.
type Safety uint8

const (
	// NoOverflow: the integer result of add/sub/mul/neg (checked or
	// wrapping) is exactly representable, so no overflow check is needed
	// and the operation never wraps.
	NoOverflow Safety = 1 << iota
	// NonZeroDivisor: the divisor of div/rem is never zero.
	NonZeroDivisor
	// NoDivOverflow: a signed div/rem never computes MIN / -1.
	NoDivOverflow
	// ShiftInRange: the shift amount is always less than the bit width.
	ShiftInRange
)

// Has reports whether all bits of x are set in s.
func (s Safety) Has(x Safety) bool { return s&x == x }

// String lists the set bits, e.g. "no-overflow nonzero".
func (s Safety) String() string {
	var parts []string
	for _, b := range []struct {
		bit  Safety
		name string
	}{{NoOverflow, "no-overflow"}, {NonZeroDivisor, "nonzero"}, {NoDivOverflow, "no-div-overflow"}, {ShiftInRange, "shift-in-range"}} {
		if s&b.bit != 0 {
			parts = append(parts, b.name)
		}
	}
	return strings.Join(parts, " ")
}

// Binary is Dst = Op X, Y. X and Y have the same type. For comparisons Dst
// is bool.
type Binary struct {
	At
	Dst  *Reg
	Op   Op
	X, Y Value
	Safe Safety // checks proven unnecessary
}

// Unary is Dst = Op X.
type Unary struct {
	At
	Dst  *Reg
	Op   Op
	X    Value
	Safe Safety // checks proven unnecessary (NoOverflow for neg)
}

// PhiEdge is one incoming value of a phi: Val when control arrives from Pred.
type PhiEdge struct {
	Pred *Block
	Val  Value
}

// Phi selects a value by the predecessor control came from. Phis appear
// only at the start of a block, before any other instruction, and have
// exactly one edge per predecessor of the block. Lowering does not produce
// phis; the optimizer's slot promotion (mem2reg) does.
type Phi struct {
	At
	Dst   *Reg
	Edges []PhiEdge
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

func (*Phi) isInstr() {}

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

// NumRegs returns one more than the highest register ID allocated so far,
// a bound for tables indexed by register ID.
func (f *Func) NumRegs() int { return f.nextReg }

// Renumber gives blocks the IDs 0..n-1 in their current order. Passes that
// delete or reorder blocks call it so that block names stay dense.
func (f *Func) Renumber() {
	for i, b := range f.Blocks {
		b.ID = i
	}
}

// Dst returns the register an instruction defines, or nil.
func Dst(in Instr) *Reg {
	switch in := in.(type) {
	case *ArrayMake:
		return in.Dst
	case *IndexLoad:
		return in.Dst
	case *Phi:
		return in.Dst
	case *Load:
		return in.Dst
	case *Binary:
		return in.Dst
	case *Unary:
		return in.Dst
	case *Conv:
		return in.Dst
	case *Call:
		return in.Dst
	}
	return nil
}

// Operands calls fn with a pointer to each value operand of an instruction,
// so that callers can read or replace operands in place.
func Operands(in Instr, fn func(*Value)) {
	switch in := in.(type) {
	case *ArrayMake:
		for i := range in.Elems {
			fn(&in.Elems[i])
		}
	case *IndexLoad:
		fn(&in.Index)
	case *IndexStore:
		fn(&in.Index)
		fn(&in.Val)
	case *Phi:
		for i := range in.Edges {
			fn(&in.Edges[i].Val)
		}
	case *Store:
		fn(&in.Val)
	case *Binary:
		fn(&in.X)
		fn(&in.Y)
	case *Unary:
		fn(&in.X)
	case *Conv:
		fn(&in.X)
	case *Call:
		for i := range in.Args {
			fn(&in.Args[i])
		}
	case *Print:
		if in.Val != nil {
			fn(&in.Val)
		}
	}
}

// TermOperands calls fn with a pointer to each value operand of a terminator.
func TermOperands(t Term, fn func(*Value)) {
	switch t := t.(type) {
	case *Ret:
		if t.Val != nil {
			fn(&t.Val)
		}
	case *Branch:
		fn(&t.Cond)
	case *Panic:
		fn(&t.Msg)
	}
}

// CanTrap reports whether executing the instruction may panic, given the
// module's overflow mode (wrap is true for `--overflow wrap`) and the
// instruction's proven Safety bits.
func CanTrap(in Instr, wrap bool) bool {
	switch in := in.(type) {
	case *IndexLoad, *IndexStore:
		return true // bounds checks remain observable in every overflow mode
	case *Binary:
		t := in.X.Type()
		if t.Kind != TInt {
			return false
		}
		switch in.Op {
		case OpAdd, OpSub, OpMul:
			return !wrap && !in.Safe.Has(NoOverflow)
		case OpDiv, OpRem:
			if !in.Safe.Has(NonZeroDivisor) {
				return true
			}
			return t.Signed && !in.Safe.Has(NoDivOverflow)
		case OpShl, OpShr:
			return !in.Safe.Has(ShiftInRange)
		}
		return false
	case *Unary:
		return in.Op == OpNeg && in.X.Type().Kind == TInt && !wrap && !in.Safe.Has(NoOverflow)
	case *Call:
		return true // conservatively: the callee may panic
	}
	return false
}

// HasSideEffects reports whether an instruction does more than compute its
// result: writes a slot, prints, calls a function (which may do either,
// panic or not terminate), or may trap. Instructions without side effects
// may be removed when their result is unused.
func HasSideEffects(in Instr, wrap bool) bool {
	switch in.(type) {
	case *Store, *IndexStore, *Print, *Call:
		return true
	}
	return CanTrap(in, wrap)
}

// NewLocal allocates a local slot.
func (f *Func) NewLocal(name string, t Type) *Local {
	id := 0
	if n := len(f.Locals); n > 0 {
		id = f.Locals[n-1].ID + 1
	}
	l := &Local{ID: id, Name: name, T: t}
	f.Locals = append(f.Locals, l)
	return l
}

// NewBlock appends a new block.
func (f *Func) NewBlock(label string) *Block {
	b := &Block{ID: len(f.Blocks), Label: label}
	f.Blocks = append(f.Blocks, b)
	return b
}
