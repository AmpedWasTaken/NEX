package optimize

import (
	"math/bits"
	"strconv"

	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

// Integer intervals for range analysis.
//
// Bounds are exact mathematical integers held in 128 bits, so interval
// arithmetic on any 64-bit type never wraps: the result of an operation is
// computed exactly and then compared with the type's range to decide
// whether the operation can overflow. Values of every integer type lie in
// [-2^63, 2^64-1]; products of two such values fit in 129 bits, so a
// multiplication that would leave 128 bits is reported as "huge" instead.

type i128 struct {
	hi int64
	lo uint64
}

func fromI64(x int64) i128 {
	if x < 0 {
		return i128{-1, uint64(x)}
	}
	return i128{0, uint64(x)}
}

func fromU64(x uint64) i128 { return i128{0, x} }

func (a i128) add(b i128) i128 {
	lo, c := bits.Add64(a.lo, b.lo, 0)
	return i128{a.hi + b.hi + int64(c), lo}
}

func (a i128) neg() i128 {
	lo := ^a.lo + 1
	hi := ^a.hi
	if lo == 0 {
		hi++
	}
	return i128{hi, lo}
}

func (a i128) sub(b i128) i128 { return a.add(b.neg()) }

func (a i128) cmp(b i128) int {
	switch {
	case a.hi < b.hi:
		return -1
	case a.hi > b.hi:
		return 1
	case a.lo < b.lo:
		return -1
	case a.lo > b.lo:
		return 1
	}
	return 0
}

func (a i128) sign() int {
	if a.hi < 0 {
		return -1
	}
	if a.hi == 0 && a.lo == 0 {
		return 0
	}
	return 1
}

// mul returns a*b, or ok=false if the magnitude does not fit.
func (a i128) mul(b i128) (i128, bool) {
	sa, sb := a.sign(), b.sign()
	ma, mb := a, b
	if sa < 0 {
		ma = a.neg()
	}
	if sb < 0 {
		mb = b.neg()
	}
	if ma.hi != 0 || mb.hi != 0 {
		return i128{}, false // magnitude >= 2^64: cannot occur for in-range bounds
	}
	h, l := bits.Mul64(ma.lo, mb.lo)
	if h >= 1<<63 {
		return i128{}, false
	}
	r := i128{int64(h), l}
	if sa*sb < 0 {
		r = r.neg()
	}
	return r, true
}

func (a i128) String() string {
	if a.hi == 0 {
		return strconv.FormatUint(a.lo, 10)
	}
	if a.hi == -1 && a.lo >= 1<<63 {
		return strconv.FormatInt(int64(a.lo), 10)
	}
	if a.sign() < 0 {
		return "-" + a.neg().String()
	}
	return "huge"
}

func min128(a, b i128) i128 {
	if a.cmp(b) <= 0 {
		return a
	}
	return b
}

func max128(a, b i128) i128 {
	if a.cmp(b) >= 0 {
		return a
	}
	return b
}

// interval is a set of integers [lo, hi]; empty means "no value yet" (the
// bottom of the lattice, e.g. code not yet reached by the analysis).
type interval struct {
	lo, hi i128
	empty  bool
}

var emptyIv = interval{empty: true}

func point(x i128) interval { return interval{lo: x, hi: x} }

// typeRange is the set of values of an integer-like type.
func typeRange(t ir.Type) interval {
	switch t.Kind {
	case ir.TBool:
		return interval{lo: fromI64(0), hi: fromI64(1)}
	case ir.TChar:
		return interval{lo: fromI64(0), hi: fromI64(0x10FFFF)}
	case ir.TInt:
		if t.Signed {
			return interval{lo: fromI64(ir.SignExtend(ir.MinInt(t), t.Bits)), hi: fromI64(int64(ir.MaxInt(t)))}
		}
		return interval{lo: fromU64(0), hi: fromU64(ir.MaxInt(t))}
	}
	return interval{}
}

// constIv returns the value of an integer-like constant as a point.
func constIv(c *ir.Const) interval {
	v := ir.ConstVal(c).I
	if c.T.Kind == ir.TInt && c.T.Signed {
		return point(fromI64(ir.SignExtend(v, c.T.Bits)))
	}
	return point(fromU64(v))
}

func (a interval) within(b interval) bool {
	if a.empty {
		return true
	}
	if b.empty {
		return false
	}
	return a.lo.cmp(b.lo) >= 0 && a.hi.cmp(b.hi) <= 0
}

func (a interval) union(b interval) interval {
	if a.empty {
		return b
	}
	if b.empty {
		return a
	}
	return interval{lo: min128(a.lo, b.lo), hi: max128(a.hi, b.hi)}
}

func (a interval) intersect(b interval) interval {
	if a.empty || b.empty {
		return emptyIv
	}
	lo, hi := max128(a.lo, b.lo), min128(a.hi, b.hi)
	if lo.cmp(hi) > 0 {
		return emptyIv
	}
	return interval{lo: lo, hi: hi}
}

func (a interval) equal(b interval) bool {
	if a.empty || b.empty {
		return a.empty == b.empty
	}
	return a.lo == b.lo && a.hi == b.hi
}

func (a interval) contains(x i128) bool {
	return !a.empty && a.lo.cmp(x) <= 0 && x.cmp(a.hi) <= 0
}

func (a interval) isPoint() bool { return !a.empty && a.lo == a.hi }

func (a interval) String() string {
	if a.empty {
		return "{}"
	}
	if a.lo == a.hi {
		return "[" + a.lo.String() + "]"
	}
	return "[" + a.lo.String() + ", " + a.hi.String() + "]"
}

// huge marks results whose bounds left 128 bits; every type check fails.
var hugeIv = interval{lo: i128{hi: -1 << 62}, hi: i128{hi: 1 << 62}}

func ivAdd(a, b interval) interval {
	if a.empty || b.empty {
		return emptyIv
	}
	return interval{lo: a.lo.add(b.lo), hi: a.hi.add(b.hi)}
}

func ivSub(a, b interval) interval {
	if a.empty || b.empty {
		return emptyIv
	}
	return interval{lo: a.lo.sub(b.hi), hi: a.hi.sub(b.lo)}
}

func ivNeg(a interval) interval {
	if a.empty {
		return emptyIv
	}
	return interval{lo: a.hi.neg(), hi: a.lo.neg()}
}

func ivMul(a, b interval) interval {
	if a.empty || b.empty {
		return emptyIv
	}
	var lo, hi i128
	for i, p := range [4][2]i128{{a.lo, b.lo}, {a.lo, b.hi}, {a.hi, b.lo}, {a.hi, b.hi}} {
		r, ok := p[0].mul(p[1])
		if !ok {
			return hugeIv
		}
		if i == 0 {
			lo, hi = r, r
		} else {
			lo, hi = min128(lo, r), max128(hi, r)
		}
	}
	return interval{lo: lo, hi: hi}
}

// toI64/toU64 read a bound known to lie in a 64-bit type's range.
func (a i128) toI64() int64  { return int64(a.lo) }
func (a i128) toU64() uint64 { return a.lo }

// ivDiv is truncating division for divisors that exclude zero. For a fixed
// divisor sign the quotient is monotone in each operand, so the extremes
// are at the corners.
func ivDiv(a, b interval, signed bool) interval {
	if a.empty || b.empty {
		return emptyIv
	}
	if b.contains(i128{}) {
		return interval{} // caller substitutes the type range
	}
	var lo, hi i128
	for i, p := range [4][2]i128{{a.lo, b.lo}, {a.lo, b.hi}, {a.hi, b.lo}, {a.hi, b.hi}} {
		var r i128
		if signed {
			x, y := p[0].toI64(), p[1].toI64()
			if y == -1 && x == -1<<63 {
				r = fromU64(1 << 63) // the exact quotient; overflow is checked separately
			} else {
				r = fromI64(x / y)
			}
		} else {
			r = fromU64(p[0].toU64() / p[1].toU64())
		}
		if i == 0 {
			lo, hi = r, r
		} else {
			lo, hi = min128(lo, r), max128(hi, r)
		}
	}
	return interval{lo: lo, hi: hi}
}

// ivRem bounds a remainder by a divisor that excludes zero: its magnitude
// is below the divisor's and at most the dividend's, and it has the
// dividend's sign.
func ivRem(a, b interval) interval {
	if a.empty || b.empty {
		return emptyIv
	}
	maxD := max128(abs128(b.lo), abs128(b.hi)).sub(fromI64(1)) // largest |r|
	if a.lo.sign() >= 0 {
		if a.hi.cmp(min128(abs128(b.lo), abs128(b.hi))) < 0 {
			return a // dividend smaller than every divisor: x % d == x
		}
		return interval{lo: fromI64(0), hi: min128(a.hi, maxD)}
	}
	if a.hi.sign() <= 0 {
		return interval{lo: max128(a.lo, maxD.neg()), hi: fromI64(0)}
	}
	return interval{lo: max128(a.lo, maxD.neg()), hi: min128(a.hi, maxD)}
}

func abs128(x i128) i128 {
	if x.sign() < 0 {
		return x.neg()
	}
	return x
}

// bitLimit returns 2^bitlen(x)-1 for x >= 0: the largest value with no
// higher bit set than x's highest.
func bitLimit(x i128) i128 {
	if x.hi != 0 {
		return i128{hi: 1 << 62}
	}
	n := bits.Len64(x.lo)
	if n == 64 {
		return fromU64(^uint64(0))
	}
	return fromU64(uint64(1)<<n - 1)
}
