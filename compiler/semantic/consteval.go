package semantic

import (
	"go/constant"
	"math"
	"math/big"

	"github.com/AmpedWasTaken/NEX/compiler/token"
	"github.com/AmpedWasTaken/NEX/compiler/types"
)

// Constant arithmetic follows exactly the runtime semantics defined in
// docs/specification/type-system.md, so folding never changes a program's
// meaning: integer overflow, division by zero and out-of-range shifts are
// errors (at runtime they panic); float operations follow IEEE 754 and are
// not folded when the result is not finite.

func bigOf(v constant.Value) *big.Int {
	switch x := constant.Val(v).(type) {
	case int64:
		return big.NewInt(x)
	case *big.Int:
		return new(big.Int).Set(x)
	}
	return new(big.Int)
}

func floatOf(v constant.Value) float64 {
	f, _ := constant.Float64Val(constant.ToFloat(v))
	return f
}

// wrap truncates v to the bit width of integer type t (two's complement).
func wrap(v *big.Int, t types.Type) *big.Int {
	bits := uint(types.Bits(t))
	mod := new(big.Int).Lsh(big.NewInt(1), bits)
	r := new(big.Int).Mod(v, mod) // 0 <= r < 2^bits
	if types.IsSigned(t) && r.Bit(int(bits-1)) == 1 {
		r.Sub(r, mod)
	}
	return r
}

func roundFloat(f float64, t types.Type) float64 {
	if t == types.F32 {
		return float64(float32(f))
	}
	return f
}

func makeFloat(f float64) constant.Value { return constant.MakeFloat64(f) }

// foldUnary evaluates op x where x has type t. ok is false when the
// expression cannot be folded; msg is non-empty when folding found an error
// that would panic at runtime.
func foldUnary(op token.Kind, x constant.Value, t types.Type) (v constant.Value, ok bool, msg string) {
	switch {
	case op == token.Minus && types.IsInteger(t):
		r := new(big.Int).Neg(bigOf(x))
		if !types.FitsInt(t, r) {
			return nil, false, "negation overflows " + t.String()
		}
		return constant.Make(r), true, ""
	case op == token.Minus && types.IsFloat(t):
		return makeFloat(-floatOf(x)), true, ""
	case op == token.Bang && t == types.Bool:
		return constant.MakeBool(!constant.BoolVal(x)), true, ""
	case op == token.Bang && types.IsInteger(t):
		return constant.Make(wrap(new(big.Int).Not(bigOf(x)), t)), true, ""
	}
	return nil, false, ""
}

// foldBinary evaluates x op y where both operands have type t.
func foldBinary(op token.Kind, x, y constant.Value, t types.Type) (v constant.Value, ok bool, msg string) {
	switch {
	case types.IsInteger(t) || t == types.Char:
		return foldInt(op, bigOf(x), bigOf(y), t)
	case types.IsFloat(t):
		return foldFloat(op, floatOf(x), floatOf(y), t)
	case t == types.Bool:
		a, b := constant.BoolVal(x), constant.BoolVal(y)
		switch op {
		case token.AndAnd, token.Amp:
			return constant.MakeBool(a && b), true, ""
		case token.OrOr, token.Pipe:
			return constant.MakeBool(a || b), true, ""
		case token.Caret, token.NotEq:
			return constant.MakeBool(a != b), true, ""
		case token.Eq:
			return constant.MakeBool(a == b), true, ""
		}
	case t == types.Str:
		a, b := constant.StringVal(x), constant.StringVal(y)
		switch op {
		case token.Eq:
			return constant.MakeBool(a == b), true, ""
		case token.NotEq:
			return constant.MakeBool(a != b), true, ""
		}
	}
	return nil, false, ""
}

func foldInt(op token.Kind, a, b *big.Int, t types.Type) (constant.Value, bool, string) {
	check := func(r *big.Int, what string) (constant.Value, bool, string) {
		if !types.FitsInt(t, r) {
			return nil, false, what + " overflows " + t.String()
		}
		return constant.Make(r), true, ""
	}
	switch op {
	case token.Plus:
		return check(new(big.Int).Add(a, b), "addition")
	case token.Minus:
		return check(new(big.Int).Sub(a, b), "subtraction")
	case token.Star:
		return check(new(big.Int).Mul(a, b), "multiplication")
	case token.PlusPct:
		return constant.Make(wrap(new(big.Int).Add(a, b), t)), true, ""
	case token.MinusPct:
		return constant.Make(wrap(new(big.Int).Sub(a, b), t)), true, ""
	case token.StarPct:
		return constant.Make(wrap(new(big.Int).Mul(a, b), t)), true, ""
	case token.Slash, token.Percent:
		if b.Sign() == 0 {
			return nil, false, "division by zero"
		}
		if op == token.Slash {
			return check(new(big.Int).Quo(a, b), "division") // truncates toward zero
		}
		q := new(big.Int).Quo(a, b)
		if !types.FitsInt(t, q) {
			return nil, false, "remainder overflows " + t.String()
		}
		return constant.Make(new(big.Int).Rem(a, b)), true, ""
	case token.Amp:
		return constant.Make(new(big.Int).And(a, b)), true, ""
	case token.Pipe:
		return constant.Make(new(big.Int).Or(a, b)), true, ""
	case token.Caret:
		return constant.Make(new(big.Int).Xor(a, b)), true, ""
	case token.Shl, token.Shr:
		bits := int64(types.Bits(t))
		if b.Sign() < 0 || b.Cmp(big.NewInt(bits)) >= 0 {
			return nil, false, "shift amount out of range for " + t.String()
		}
		n := uint(b.Uint64())
		if op == token.Shl {
			return constant.Make(wrap(new(big.Int).Lsh(a, n), t)), true, ""
		}
		return constant.Make(new(big.Int).Rsh(a, n)), true, "" // arithmetic for negatives
	case token.Eq:
		return constant.MakeBool(a.Cmp(b) == 0), true, ""
	case token.NotEq:
		return constant.MakeBool(a.Cmp(b) != 0), true, ""
	case token.Lt:
		return constant.MakeBool(a.Cmp(b) < 0), true, ""
	case token.LtEq:
		return constant.MakeBool(a.Cmp(b) <= 0), true, ""
	case token.Gt:
		return constant.MakeBool(a.Cmp(b) > 0), true, ""
	case token.GtEq:
		return constant.MakeBool(a.Cmp(b) >= 0), true, ""
	}
	return nil, false, ""
}

func foldFloat(op token.Kind, a, b float64, t types.Type) (constant.Value, bool, string) {
	var r float64
	switch op {
	case token.Plus:
		r = a + b
	case token.Minus:
		r = a - b
	case token.Star:
		r = a * b
	case token.Slash:
		r = a / b
	case token.Percent:
		r = math.Mod(a, b)
	case token.Eq:
		return constant.MakeBool(a == b), true, ""
	case token.NotEq:
		return constant.MakeBool(a != b), true, ""
	case token.Lt:
		return constant.MakeBool(a < b), true, ""
	case token.LtEq:
		return constant.MakeBool(a <= b), true, ""
	case token.Gt:
		return constant.MakeBool(a > b), true, ""
	case token.GtEq:
		return constant.MakeBool(a >= b), true, ""
	default:
		return nil, false, ""
	}
	r = roundFloat(r, t)
	if math.IsInf(r, 0) || math.IsNaN(r) {
		return nil, false, "" // left to runtime (IEEE 754)
	}
	return makeFloat(r), true, ""
}

// foldCast evaluates x as to, where x has type from. Casts never fail.
func foldCast(x constant.Value, from, to types.Type) (constant.Value, bool) {
	switch {
	case (types.IsInteger(from) || from == types.Char) && types.IsInteger(to):
		return constant.Make(wrap(bigOf(x), to)), true
	case from == types.Bool && types.IsInteger(to):
		if constant.BoolVal(x) {
			return constant.MakeInt64(1), true
		}
		return constant.MakeInt64(0), true
	case types.IsInteger(from) && types.IsFloat(to):
		f, _ := new(big.Float).SetInt(bigOf(x)).Float64()
		return makeFloat(roundFloat(f, to)), true
	case types.IsFloat(from) && types.IsFloat(to):
		r := roundFloat(floatOf(x), to)
		if math.IsInf(r, 0) {
			return nil, false
		}
		return makeFloat(r), true
	case types.IsFloat(from) && types.IsInteger(to):
		// Saturating, truncating toward zero; NaN becomes 0.
		f := math.Trunc(floatOf(x))
		lo, hi := types.IntRange(to)
		if math.IsNaN(f) {
			return constant.MakeInt64(0), true
		}
		if math.IsInf(f, 0) {
			if f > 0 {
				return constant.Make(hi), true
			}
			return constant.Make(lo), true
		}
		bf := new(big.Float).SetFloat64(f)
		v, _ := bf.Int(nil)
		if v.Cmp(lo) < 0 {
			v = lo
		} else if v.Cmp(hi) > 0 {
			v = hi
		}
		return constant.Make(v), true
	case from == types.U8 && to == types.Char:
		return x, true
	}
	return nil, false
}

// IntValue returns an integer constant as its two's complement uint64 bit
// pattern for a type of at most 64 bits.
func IntValue(v constant.Value) uint64 {
	b := bigOf(v)
	if b.Sign() < 0 {
		b = new(big.Int).Add(b, new(big.Int).Lsh(big.NewInt(1), 64))
	}
	return b.Uint64()
}

// FloatValue returns a float constant as float64.
func FloatValue(v constant.Value) float64 { return floatOf(v) }
