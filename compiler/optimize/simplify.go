package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name: "simplify",
		Description: "algebraic simplification (x+0, x*1, x*0, x-x, x&x, shifts by 0, double negation, x==x on integers, ...), " +
			"copy propagation through trivial phis, redundant conversion chains, constant folding, and operand canonicalization",
		Func: simplify,
	})
}

func isCommutative(op ir.Op) bool {
	switch op {
	case ir.OpAdd, ir.OpMul, ir.OpAddWrap, ir.OpMulWrap, ir.OpAnd, ir.OpOr, ir.OpXor, ir.OpEq, ir.OpNe:
		return true
	}
	return false
}

// mirror returns the comparison that holds with swapped operands.
func mirror(op ir.Op) ir.Op {
	switch op {
	case ir.OpLt:
		return ir.OpGt
	case ir.OpGt:
		return ir.OpLt
	case ir.OpLe:
		return ir.OpGe
	case ir.OpGe:
		return ir.OpLe
	}
	return op
}

func constIs(v ir.Value, bits uint64) bool {
	c, ok := v.(*ir.Const)
	if !ok || (c.T.Kind != ir.TInt && c.T.Kind != ir.TBool) {
		return false
	}
	return ir.ConstVal(c).I == bits&ir.Mask(ir.Width(c.T))
}

func allOnes(t ir.Type) uint64 { return ir.Mask(ir.Width(t)) }

// simplify rewrites instructions to simpler equivalents until nothing
// changes. Every rule preserves traps: an identity is applied only when the
// replaced instruction can never trap (for example x * 0 cannot overflow);
// otherwise the instruction is left alone.
func simplify(c *Context, f *ir.Func) bool {
	total := 0
	for {
		repl := map[*ir.Reg]ir.Value{}
		defs := map[*ir.Reg]ir.Instr{}
		for _, b := range f.Blocks {
			for _, in := range b.Instrs {
				if d := ir.Dst(in); d != nil {
					defs[d] = in
				}
			}
		}
		n := 0
		for _, b := range f.Blocks {
			n += deleteInstrs(b, func(in ir.Instr) bool {
				d := ir.Dst(in)
				if d == nil {
					return false
				}
				if v := simplifyInstr(c, in, defs); v != nil {
					repl[d] = v
					return true
				}
				return false
			})
			// Branch on `not c`: branch on c with swapped targets.
			if br, ok := b.Term.(*ir.Branch); ok {
				if r, ok := br.Cond.(*ir.Reg); ok {
					if u, ok := defs[r].(*ir.Unary); ok && u.Op == ir.OpNot && u.X.Type() == ir.Bool {
						br.Cond, br.Then, br.Else = u.X, br.Else, br.Then
						n++
					}
				}
			}
		}
		ir.Substitute(f, repl)
		total += n
		if n == 0 {
			break
		}
	}
	c.Changed(total)
	return total > 0
}

// simplifyInstr returns a value equal to in's result if in can be removed,
// or nil. It may also rewrite in place (canonicalization), counted through
// the returned value being nil but the instruction changed; such rewrites
// are idempotent so the fixed point terminates.
func simplifyInstr(c *Context, in ir.Instr, defs map[*ir.Reg]ir.Instr) ir.Value {
	switch in := in.(type) {
	case *ir.Phi:
		// All incoming values equal (ignoring the phi itself): a copy.
		var v ir.Value
		for _, e := range in.Edges {
			if e.Val == in.Dst {
				continue
			}
			if v == nil {
				v = e.Val
			} else if !sameValue(v, e.Val) {
				return nil
			}
		}
		if v == nil {
			return zeroConst(in.Dst.T) // only self-references: never executed with a value
		}
		return v
	case *ir.Binary:
		return simplifyBinary(c, in, defs)
	case *ir.Unary:
		if k, ok := isConst(in.X); ok {
			if r := foldInstr(in, c.Wrap, []*ir.Const{k}); r != nil {
				return r
			}
			return nil
		}
		// not(not x) = x; neg(neg x) = x (if the inner negation did not
		// trap, the outer cannot overflow).
		if r, ok := in.X.(*ir.Reg); ok {
			if inner, ok := defs[r].(*ir.Unary); ok && inner.Op == in.Op && in.X.Type().Kind != ir.TFloat {
				return inner.X
			}
		}
	case *ir.Conv:
		if k, ok := isConst(in.X); ok {
			return foldInstr(in, c.Wrap, []*ir.Const{k})
		}
		return simplifyConv(in, defs)
	}
	return nil
}

func simplifyBinary(c *Context, in *ir.Binary, defs map[*ir.Reg]ir.Instr) ir.Value {
	t := in.X.Type()
	kx, xc := isConst(in.X)
	ky, yc := isConst(in.Y)
	if xc && yc {
		if r := foldInstr(in, c.Wrap, []*ir.Const{kx, ky}); r != nil {
			return r
		}
		return nil // traps: keep it
	}
	// Canonical form: constant operand on the right.
	if xc && !yc {
		if isCommutative(in.Op) {
			in.X, in.Y = in.Y, in.X
		} else if in.Op.IsCompare() && t.Kind != ir.TFloat {
			in.X, in.Y = in.Y, in.X
			in.Op = mirror(in.Op)
		}
	}
	x, y := in.X, in.Y
	if t.Kind != ir.TInt && t.Kind != ir.TBool && t.Kind != ir.TChar {
		return nil // no float algebra: -0.0 and NaN make most identities wrong
	}
	zero := ir.IntConst(t, 0)
	switch in.Op {
	case ir.OpAdd, ir.OpAddWrap:
		if constIs(y, 0) {
			return x
		}
	case ir.OpSub, ir.OpSubWrap:
		if constIs(y, 0) {
			return x
		}
		if sameValue(x, y) {
			return zero // x - x never overflows
		}
	case ir.OpMul, ir.OpMulWrap:
		if constIs(y, 1) {
			return x
		}
		if constIs(y, 0) {
			return zero // x * 0 never overflows
		}
	case ir.OpDiv:
		if constIs(y, 1) {
			return x // never traps: divisor 1
		}
	case ir.OpRem:
		if constIs(y, 1) {
			return zero
		}
	case ir.OpAnd:
		if constIs(y, 0) {
			return zero
		}
		if constIs(y, allOnes(t)) || sameValue(x, y) {
			return x
		}
	case ir.OpOr:
		if constIs(y, 0) || sameValue(x, y) {
			return x
		}
		if constIs(y, allOnes(t)) {
			return ir.IntConst(t, allOnes(t))
		}
	case ir.OpXor:
		if constIs(y, 0) {
			return x
		}
		if sameValue(x, y) {
			return zero
		}
	case ir.OpShl, ir.OpShr:
		if constIs(y, 0) {
			return x // 0 < width: never traps
		}
	case ir.OpEq, ir.OpLe, ir.OpGe:
		if sameValue(x, y) {
			return ir.BoolConst(true)
		}
	case ir.OpNe, ir.OpLt, ir.OpGt:
		if sameValue(x, y) {
			return ir.BoolConst(false)
		}
	}
	// Comparisons against a type bound decide themselves.
	if in.Op.IsCompare() && yc && t.Kind == ir.TInt {
		v := ir.ConstVal(ky).I
		lo, hi := ir.MinInt(t), ir.MaxInt(t)
		switch {
		case in.Op == ir.OpLt && v == lo, in.Op == ir.OpGt && v == hi:
			return ir.BoolConst(false)
		case in.Op == ir.OpGe && v == lo, in.Op == ir.OpLe && v == hi:
			return ir.BoolConst(true)
		}
	}
	return nil
}

// simplifyConv removes conversion chains: extending and truncating back
// gives the original value; two extensions, or an extension followed by a
// truncation to a width no larger than the source, are one conversion.
func simplifyConv(in *ir.Conv, defs map[*ir.Reg]ir.Instr) ir.Value {
	r, ok := in.X.(*ir.Reg)
	if !ok {
		return nil
	}
	inner, ok := defs[r].(*ir.Conv)
	if !ok {
		return nil
	}
	switch {
	case in.Kind == ir.ConvIntToInt && inner.Kind == ir.ConvIntToInt:
		a, b, cT := inner.X.Type(), inner.Dst.T, in.Dst.T
		if b.Bits <= a.Bits {
			return nil // inner truncates or reinterprets: information may be lost
		}
		if cT == a {
			return inner.X // extend, then truncate back
		}
		// Truncating an extension (to any width up to b) gives the same bits
		// as converting the original directly: a truncation if c is no
		// wider than a, otherwise an extension with a's signedness. Two
		// extensions combine unless a signed value is first sign-extended
		// into an unsigned type and then zero-extended (i8 -> u16 -> u32).
		if cT.Bits <= b.Bits || !a.Signed || b.Signed {
			in.X = inner.X
		}
		return nil
	case in.Kind == ir.ConvFloatToFloat && inner.Kind == ir.ConvFloatToFloat:
		if inner.X.Type().Bits < inner.Dst.T.Bits && in.Dst.T == inner.X.Type() {
			return inner.X // f32 -> f64 -> f32 is exact
		}
	}
	return nil
}
