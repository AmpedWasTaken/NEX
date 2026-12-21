package ir

import (
	"math"
	"math/big"
	"math/bits"
)

// Evaluation of IR operations on concrete values, with exact NEX semantics.
// This is the single definition of what an operation computes and when it
// traps; the optimizer's constant folding and the reference interpreter
// (package interp) both use it, and the LLVM backend implements the same
// rules in machine code.

// Val is a concrete IR value. Integers, bools and chars are bit patterns
// zero-extended from their width; floats are float64 (an f32 value is held
// exactly, already rounded to single precision); strings are Go strings.
type Val struct {
	I uint64
	F float64
	S string
	// Array is immutable shared storage; the interpreter copies on indexed writes.
	Array *[]Val
}

// Trap identifies a run-time check that fails.
type Trap int

const (
	NoTrap          Trap = iota
	TrapOverflow         // integer + - * or negation overflowed
	TrapDivZero          // division or remainder by zero
	TrapDivOverflow      // signed MIN / -1 or MIN % -1
	TrapShift            // shift amount >= bit width
)

// Message is the panic message the runtime prints for a trap.
func (t Trap) Message() string {
	switch t {
	case TrapOverflow, TrapDivOverflow:
		return "arithmetic overflow"
	case TrapDivZero:
		return "division by zero"
	case TrapShift:
		return "shift amount out of range"
	}
	return ""
}

// Safety returns the Safety bit that claims this trap cannot happen.
func (t Trap) Safety() Safety {
	switch t {
	case TrapOverflow:
		return NoOverflow
	case TrapDivZero:
		return NonZeroDivisor
	case TrapDivOverflow:
		return NoDivOverflow
	case TrapShift:
		return ShiftInRange
	}
	return 0
}

// Width is the number of value bits of an integer-like type (1 for bool).
func Width(t Type) int {
	switch t.Kind {
	case TBool:
		return 1
	case TInt, TChar:
		return t.Bits
	}
	return 64
}

// Mask returns the low-bits mask for a width.
func Mask(width int) uint64 {
	if width >= 64 {
		return ^uint64(0)
	}
	return uint64(1)<<width - 1
}

// SignExtend interprets the low `width` bits of v as a signed integer.
func SignExtend(v uint64, width int) int64 {
	if width >= 64 {
		return int64(v)
	}
	s := 64 - width
	return int64(v<<s) >> s
}

// MinInt and MaxInt return the bounds of an integer type as bit patterns.
func MinInt(t Type) uint64 {
	if t.Signed {
		return uint64(1) << (t.Bits - 1)
	}
	return 0
}

// MaxInt returns the largest value of an integer type as a bit pattern.
func MaxInt(t Type) uint64 {
	if t.Signed {
		return Mask(t.Bits - 1)
	}
	return Mask(t.Bits)
}

// ConstVal returns the value of a constant.
func ConstVal(c *Const) Val {
	switch c.T.Kind {
	case TFloat:
		f := c.Float
		if c.T.Bits == 32 {
			f = float64(float32(f))
		}
		return Val{F: f}
	case TStr:
		return Val{S: c.Str}
	}
	return Val{I: c.Int & Mask(Width(c.T))}
}

// MakeConst returns a constant of type t holding v.
func MakeConst(t Type, v Val) *Const {
	switch t.Kind {
	case TFloat:
		return &Const{T: t, Float: v.F}
	case TStr:
		return &Const{T: t, Str: v.S}
	}
	return &Const{T: t, Int: v.I & Mask(Width(t))}
}

// IntConst returns an integer (or bool/char) constant with the given bits.
func IntConst(t Type, bits uint64) *Const { return &Const{T: t, Int: bits & Mask(Width(t))} }

// BoolConst returns true or false.
func BoolConst(b bool) *Const {
	if b {
		return &Const{T: Bool, Int: 1}
	}
	return &Const{T: Bool}
}

// AddOverflows computes x + y in type t and reports overflow.
func AddOverflows(t Type, x, y uint64) (uint64, bool) {
	w := t.Bits
	r := (x + y) & Mask(w)
	if t.Signed {
		a, b := SignExtend(x, w), SignExtend(y, w)
		if w == 64 {
			s := a + b
			return r, (a >= 0) == (b >= 0) && (s >= 0) != (a >= 0)
		}
		return r, a+b != SignExtend(r, w)
	}
	if w == 64 {
		_, c := bits.Add64(x, y, 0)
		return r, c != 0
	}
	return r, x+y > Mask(w)
}

// SubOverflows computes x - y in type t and reports overflow.
func SubOverflows(t Type, x, y uint64) (uint64, bool) {
	w := t.Bits
	r := (x - y) & Mask(w)
	if t.Signed {
		a, b := SignExtend(x, w), SignExtend(y, w)
		if w == 64 {
			s := a - b
			return r, (a >= 0) != (b >= 0) && (s >= 0) != (a >= 0)
		}
		return r, a-b != SignExtend(r, w)
	}
	return r, y > x
}

// MulOverflows computes x * y in type t and reports overflow.
func MulOverflows(t Type, x, y uint64) (uint64, bool) {
	w := t.Bits
	r := (x * y) & Mask(w)
	if t.Signed {
		a, b := SignExtend(x, w), SignExtend(y, w)
		if w <= 32 {
			return r, a*b != SignExtend(r, w)
		}
		p := new(big.Int).Mul(big.NewInt(a), big.NewInt(b))
		return r, !p.IsInt64() || p.Int64() != SignExtend(r, w)
	}
	hi, lo := bits.Mul64(x, y)
	if w == 64 {
		return r, hi != 0
	}
	return r, hi != 0 || lo > Mask(w)
}

// EvalBinary evaluates a binary operation. wrap selects `--overflow wrap`
// for the checked + - *. It returns the trap that the operation raises, in
// which case the value is meaningless. Proven Safety bits are ignored: the
// caller decides what a trap on a "safe" instruction means.
func EvalBinary(op Op, t Type, x, y Val, wrap bool) (Val, Trap) {
	switch t.Kind {
	case TStr:
		eq := x.S == y.S
		if op == OpNe {
			eq = !eq
		}
		return boolVal(eq), NoTrap
	case TFloat:
		return floatBinary(op, t.Bits, x.F, y.F), NoTrap
	}
	w := Width(t)
	signed := t.Kind == TInt && t.Signed
	if op.IsCompare() {
		var c int
		if signed {
			a, b := SignExtend(x.I, w), SignExtend(y.I, w)
			c = cmp3(a < b, a > b)
		} else {
			c = cmp3(x.I < y.I, x.I > y.I)
		}
		var r bool
		switch op {
		case OpEq:
			r = c == 0
		case OpNe:
			r = c != 0
		case OpLt:
			r = c < 0
		case OpLe:
			r = c <= 0
		case OpGt:
			r = c > 0
		case OpGe:
			r = c >= 0
		}
		return boolVal(r), NoTrap
	}
	switch op {
	case OpAnd:
		return Val{I: x.I & y.I}, NoTrap
	case OpOr:
		return Val{I: x.I | y.I}, NoTrap
	case OpXor:
		return Val{I: x.I ^ y.I}, NoTrap
	case OpAdd, OpSub, OpMul, OpAddWrap, OpSubWrap, OpMulWrap:
		var r uint64
		var ovf bool
		switch op {
		case OpAdd, OpAddWrap:
			r, ovf = AddOverflows(t, x.I, y.I)
		case OpSub, OpSubWrap:
			r, ovf = SubOverflows(t, x.I, y.I)
		default:
			r, ovf = MulOverflows(t, x.I, y.I)
		}
		checked := op == OpAdd || op == OpSub || op == OpMul
		if ovf && checked && !wrap {
			return Val{}, TrapOverflow
		}
		return Val{I: r}, NoTrap
	case OpDiv, OpRem:
		if y.I == 0 {
			return Val{}, TrapDivZero
		}
		if signed {
			a, b := SignExtend(x.I, w), SignExtend(y.I, w)
			if b == -1 && x.I == MinInt(t) {
				return Val{}, TrapDivOverflow
			}
			if op == OpDiv {
				return Val{I: uint64(a/b) & Mask(w)}, NoTrap
			}
			return Val{I: uint64(a%b) & Mask(w)}, NoTrap
		}
		if op == OpDiv {
			return Val{I: x.I / y.I}, NoTrap
		}
		return Val{I: x.I % y.I}, NoTrap
	case OpShl, OpShr:
		if y.I >= uint64(w) {
			return Val{}, TrapShift
		}
		if op == OpShl {
			return Val{I: (x.I << y.I) & Mask(w)}, NoTrap
		}
		if signed {
			return Val{I: uint64(SignExtend(x.I, w)>>y.I) & Mask(w)}, NoTrap
		}
		return Val{I: x.I >> y.I}, NoTrap
	}
	return Val{}, NoTrap
}

// EvalUnary evaluates neg or not.
func EvalUnary(op Op, t Type, x Val, wrap bool) (Val, Trap) {
	switch {
	case t.Kind == TFloat:
		return Val{F: -x.F}, NoTrap
	case op == OpNot && t.Kind == TBool:
		return Val{I: x.I ^ 1}, NoTrap
	case op == OpNot:
		return Val{I: ^x.I & Mask(t.Bits)}, NoTrap
	}
	r, ovf := SubOverflows(t, 0, x.I)
	if ovf && !wrap {
		return Val{}, TrapOverflow
	}
	return Val{I: r}, NoTrap
}

// NegOverflows reports whether integer negation of x overflows.
func NegOverflows(t Type, x uint64) bool {
	_, ovf := SubOverflows(t, 0, x)
	return ovf
}

// EvalConv evaluates a conversion; conversions never trap.
func EvalConv(kind ConvKind, from, to Type, x Val) Val {
	switch kind {
	case ConvIntToInt, ConvBoolToInt, ConvCharToInt, ConvU8ToChar:
		v := x.I
		if from.Kind == TInt && from.Signed {
			v = uint64(SignExtend(v, from.Bits))
		}
		return Val{I: v & Mask(Width(to))}
	case ConvIntToFloat:
		prec := uint(53)
		if to.Bits == 32 {
			prec = 24
		}
		bf := new(big.Float).SetPrec(prec).SetMode(big.ToNearestEven)
		if from.Signed {
			bf.SetInt64(SignExtend(x.I, from.Bits))
		} else {
			bf.SetUint64(x.I)
		}
		f, _ := bf.Float64()
		return Val{F: f}
	case ConvFloatToInt:
		return Val{I: SatFloatToInt(x.F, to)}
	case ConvFloatToFloat:
		if to.Bits == 32 {
			return Val{F: float64(float32(x.F))}
		}
		return Val{F: x.F}
	}
	return x
}

// SatFloatToInt converts like llvm.fpto[su]i.sat: truncate toward zero,
// saturate at the type's bounds, NaN gives 0. The result is the bit pattern
// masked to the type's width.
func SatFloatToInt(f float64, to Type) uint64 {
	if math.IsNaN(f) {
		return 0
	}
	f = math.Trunc(f)
	w := to.Bits
	if to.Signed {
		lo := -math.Ldexp(1, w-1)
		hi := math.Ldexp(1, w-1) // exclusive
		switch {
		case f <= lo:
			return MinInt(to)
		case f >= hi:
			return MaxInt(to)
		}
		return uint64(int64(f)) & Mask(w)
	}
	if f <= 0 {
		return 0
	}
	if f >= math.Ldexp(1, w) {
		return Mask(w)
	}
	return uint64(f) & Mask(w)
}

func cmp3(lt, gt bool) int {
	switch {
	case lt:
		return -1
	case gt:
		return 1
	}
	return 0
}

func boolVal(b bool) Val {
	if b {
		return Val{I: 1}
	}
	return Val{}
}

// floatBinary evaluates a float operation with IEEE semantics at the given
// precision. Every result is explicitly converted, which in Go forbids
// fusing operations (into an FMA, for example).
func floatBinary(op Op, size int, a, b float64) Val {
	if size == 32 {
		x, y := float32(a), float32(b)
		switch op {
		case OpAdd:
			return Val{F: float64(float32(x + y))}
		case OpSub:
			return Val{F: float64(float32(x - y))}
		case OpMul:
			return Val{F: float64(float32(x * y))}
		case OpDiv:
			return Val{F: float64(float32(x / y))}
		case OpRem:
			return Val{F: float64(float32(math.Mod(float64(x), float64(y))))}
		}
	} else {
		switch op {
		case OpAdd:
			return Val{F: float64(a + b)}
		case OpSub:
			return Val{F: float64(a - b)}
		case OpMul:
			return Val{F: float64(a * b)}
		case OpDiv:
			return Val{F: float64(a / b)}
		case OpRem:
			return Val{F: math.Mod(a, b)}
		}
	}
	var r bool
	switch op {
	case OpEq:
		r = a == b
	case OpNe:
		r = a != b // unordered: true for NaN
	case OpLt:
		r = a < b
	case OpLe:
		r = a <= b
	case OpGt:
		r = a > b
	case OpGe:
		r = a >= b
	}
	return boolVal(r)
}
