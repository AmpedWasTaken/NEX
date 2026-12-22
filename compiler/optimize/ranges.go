package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name: "ranges",
		Description: "integer range analysis (intervals refined by dominating branch conditions, widening at loop phis); " +
			"marks overflow, division and shift checks that provably cannot fail, folds comparisons and branches whose outcome the ranges decide, " +
			"and explains every check it keeps",
		Func: rangesPass,
	})
}

// Range analysis.
//
// Every integer-like SSA register gets an interval that contains all values
// it can hold ("base" range, computed at its definition). Inside a block B,
// a register may be known to lie in a smaller interval because B is
// reached only through conditional edges: if B's only predecessor branches
// on `x < y` and B is the true target, then x < y holds in B and in every
// block B dominates. These refinements ("facts") are kept per block and
// combined along the dominator tree.
//
// The analysis iterates in reverse post-order until nothing changes. Phis
// at loop headers take the union of their incoming values, each evaluated
// at the end of its predecessor plus the edge condition; after a few
// increases a phi's bound is widened to the type's bound, which guarantees
// termination, and two narrowing sweeps then recover precision (the loop
// condition usually bounds the induction variable again).
//
// Soundness argument for checked operations: the result of a checked add
// is used only if the add did not trap, so its range is the exact result
// interval intersected with the type's range. A Safety bit is set only when
// the exact result interval lies inside the type's range (or the divisor
// interval excludes zero, etc.), which proves the check can never fail.

type rangeAnalysis struct {
	f    *ir.Func
	g    *ir.CFG
	wrap bool
	base map[*ir.Reg]interval
	defs map[*ir.Reg]ir.Instr
	// defBlock maps registers to their defining block (nil for parameters).
	defBlock map[*ir.Reg]*ir.Block
	// facts[b] are refinements that hold in b (and every block b
	// dominates) because of the edges entering b. factOwner[b] is the
	// nearest dominator of b (inclusive) with non-empty facts and
	// factParent[b] the nearest strict one, so lookups visit only blocks
	// that have facts.
	facts      map[*ir.Block]map[*ir.Reg]interval
	factParent map[*ir.Block]*ir.Block
	factOwner  map[*ir.Block]*ir.Block
	// regFacts lists, for each register, the blocks with a fact about it.
	// at() intersects those that dominate the block in question: the same
	// facts the factOwner chain leads to, without visiting the blocks that
	// only have facts about other registers (in long functions, such as
	// after heavy inlining, that chain grows with the function).
	regFacts  map[*ir.Reg][]*ir.Block
	increases map[*ir.Reg]int
	widen     bool
	narrowing bool
}

func isIntLike(t ir.Type) bool {
	return t.Kind == ir.TInt || t.Kind == ir.TBool || t.Kind == ir.TChar
}

func newRangeAnalysis(f *ir.Func, wrap bool) *rangeAnalysis {
	ra := &rangeAnalysis{
		f: f, g: ir.NewCFG(f), wrap: wrap,
		base:       map[*ir.Reg]interval{},
		defs:       map[*ir.Reg]ir.Instr{},
		defBlock:   map[*ir.Reg]*ir.Block{},
		facts:      map[*ir.Block]map[*ir.Reg]interval{},
		factParent: map[*ir.Block]*ir.Block{},
		factOwner:  map[*ir.Block]*ir.Block{},
		regFacts:   map[*ir.Reg][]*ir.Block{},
		increases:  map[*ir.Reg]int{},
	}
	for _, p := range f.Params {
		if p.Reg != nil && isIntLike(p.Reg.T) {
			ra.base[p.Reg] = typeRange(p.Reg.T)
		}
	}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if d := ir.Dst(in); d != nil {
				ra.defs[d] = in
				ra.defBlock[d] = b
			}
		}
	}
	return ra
}

// strictlyDominates reports whether r's definition strictly dominates b,
// so that r has one fixed value throughout any visit to b.
func (ra *rangeAnalysis) strictlyDominates(r *ir.Reg, b *ir.Block) bool {
	d, ok := ra.defBlock[r]
	if !ok {
		return true // parameter
	}
	return d != b && ra.g.Dominates(d, b)
}

// blockFacts computes the refinements that hold on entry to b:
//
//   - with a single predecessor, what its branch condition implies;
//   - otherwise, for registers defined above b, the union over the forward
//     predecessors of what holds at their ends plus the edge condition.
//     Back edges are ignored: a register defined before the loop keeps its
//     value, so a fact that holds on every entry into the loop still holds
//     when control returns along a back edge.
func (ra *rangeAnalysis) blockFacts(b *ir.Block) map[*ir.Reg]interval {
	preds := ra.g.Preds[b]
	if len(preds) == 0 {
		return nil
	}
	if len(preds) == 1 {
		return ra.edgeFacts(preds[0], b)
	}
	var fwd []*ir.Block
	for _, p := range preds {
		if ra.g.Reachable(p) && !ra.g.Dominates(b, p) {
			fwd = append(fwd, p)
		}
	}
	if len(fwd) == 0 {
		return nil
	}
	// Candidates: registers with facts on some forward edge or in some
	// forward predecessor's fact chain below b's immediate dominator.
	stop := ra.factOwner[ra.g.Idom(b)]
	cand := map[*ir.Reg]bool{}
	var order []*ir.Reg
	add := func(r *ir.Reg) {
		if !cand[r] && ra.strictlyDominates(r, b) {
			cand[r] = true
			order = append(order, r)
		}
	}
	edge := make([]map[*ir.Reg]interval, len(fwd))
	for i, p := range fwd {
		edge[i] = ra.edgeFacts(p, b)
		for _, r := range sortedRegs(edge[i]) {
			add(r)
		}
		for fb := ra.factOwner[p]; fb != nil && fb != stop; fb = ra.factParent[fb] {
			for _, r := range sortedRegs(ra.facts[fb]) {
				add(r)
			}
		}
	}
	if len(order) == 0 {
		return nil
	}
	out := map[*ir.Reg]interval{}
	for _, r := range order {
		u := emptyIv
		for i, p := range fwd {
			v, _ := ra.at(r, p)
			if e, ok := edge[i][r]; ok {
				v = v.intersect(e)
			}
			u = u.union(v)
		}
		out[r] = u
	}
	return out
}

func removeBlock(bs []*ir.Block, b *ir.Block) []*ir.Block {
	for i, x := range bs {
		if x == b {
			return append(bs[:i], bs[i+1:]...)
		}
	}
	return bs
}

// sortedRegs returns map keys ordered by register ID (determinism).
func sortedRegs(m map[*ir.Reg]interval) []*ir.Reg {
	out := make([]*ir.Reg, 0, len(m))
	for r := range m {
		out = append(out, r)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].ID < out[j-1].ID; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// setFacts stores b's facts and updates the lookup chain. Blocks are
// processed in reverse post-order, so b's dominators are already done.
func (ra *rangeAnalysis) setFacts(b *ir.Block, facts map[*ir.Reg]interval) {
	d := ra.g.Idom(b)
	parent := (*ir.Block)(nil)
	if d != nil {
		parent = ra.factOwner[d]
	}
	ra.factParent[b] = parent
	if old := ra.facts[b]; !factsEqual(old, facts) {
		for r := range old {
			if _, still := facts[r]; !still {
				ra.regFacts[r] = removeBlock(ra.regFacts[r], b)
			}
		}
		for r := range facts {
			if _, had := old[r]; !had {
				ra.regFacts[r] = append(ra.regFacts[r], b)
			}
		}
	}
	if len(facts) > 0 {
		ra.facts[b] = facts
		ra.factOwner[b] = b
	} else {
		delete(ra.facts, b)
		ra.factOwner[b] = parent
	}
}

// at returns the range of v in block b (base range plus dominating facts).
// Non-integer values have no range (ok=false).
func (ra *rangeAnalysis) at(v ir.Value, b *ir.Block) (interval, bool) {
	switch v := v.(type) {
	case *ir.Const:
		if !isIntLike(v.T) {
			return interval{}, false
		}
		return constIv(v), true
	case *ir.Reg:
		if !isIntLike(v.T) {
			return interval{}, false
		}
		r, ok := ra.base[v]
		if !ok {
			r = emptyIv // not computed yet
		}
		for _, fb := range ra.regFacts[v] {
			if ra.g.Dominates(fb, b) {
				r = r.intersect(ra.facts[fb][v])
			}
		}
		return r, true
	}
	return interval{}, false
}

// edgeFacts returns refinements implied by taking the edge from p (which
// ends in a branch) to b, computed with ranges at the end of p.
func (ra *rangeAnalysis) edgeFacts(p, b *ir.Block) map[*ir.Reg]interval {
	br, ok := p.Term.(*ir.Branch)
	if !ok || br.Then == br.Else {
		return nil
	}
	out := map[*ir.Reg]interval{}
	ra.assume(br.Cond, b == br.Then, p, out, 0)
	return out
}

// assume records what `cond == truth` implies about registers, given ranges
// at the end of block p.
func (ra *rangeAnalysis) assume(cond ir.Value, truth bool, p *ir.Block, out map[*ir.Reg]interval, depth int) {
	r, ok := cond.(*ir.Reg)
	if !ok || depth > 4 {
		return
	}
	switch in := ra.defs[r].(type) {
	case *ir.Unary:
		if in.Op == ir.OpNot {
			ra.assume(in.X, !truth, p, out, depth+1)
		}
	case *ir.Binary:
		t := in.X.Type()
		if in.Op == ir.OpAnd && t.Kind == ir.TBool && truth {
			ra.assume(in.X, true, p, out, depth+1)
			ra.assume(in.Y, true, p, out, depth+1)
			return
		}
		if in.Op == ir.OpOr && t.Kind == ir.TBool && !truth {
			ra.assume(in.X, false, p, out, depth+1)
			ra.assume(in.Y, false, p, out, depth+1)
			return
		}
		if !in.Op.IsCompare() || !isIntLike(t) {
			return
		}
		op := in.Op
		if !truth {
			op = negateCmp(op)
		}
		x, okx := ra.atWith(in.X, p, out)
		y, oky := ra.atWith(in.Y, p, out)
		if !okx || !oky || x.empty || y.empty {
			return
		}
		nx, ny := refine(op, x, y)
		if rx, ok := in.X.(*ir.Reg); ok {
			out[rx] = nx
		}
		if ry, ok := in.Y.(*ir.Reg); ok {
			out[ry] = ny
		}
	}
}

// atWith is at() combined with refinements collected so far for an edge.
func (ra *rangeAnalysis) atWith(v ir.Value, b *ir.Block, extra map[*ir.Reg]interval) (interval, bool) {
	iv, ok := ra.at(v, b)
	if r, isReg := v.(*ir.Reg); ok && isReg {
		if e, ok := extra[r]; ok {
			iv = iv.intersect(e)
		}
	}
	return iv, ok
}

func negateCmp(op ir.Op) ir.Op {
	switch op {
	case ir.OpEq:
		return ir.OpNe
	case ir.OpNe:
		return ir.OpEq
	case ir.OpLt:
		return ir.OpGe
	case ir.OpGe:
		return ir.OpLt
	case ir.OpLe:
		return ir.OpGt
	case ir.OpGt:
		return ir.OpLe
	}
	return op
}

// refine narrows x and y given that `x op y` holds.
func refine(op ir.Op, x, y interval) (interval, interval) {
	one := fromI64(1)
	switch op {
	case ir.OpLt:
		return x.intersect(interval{lo: x.lo, hi: y.hi.sub(one)}), y.intersect(interval{lo: x.lo.add(one), hi: y.hi})
	case ir.OpLe:
		return x.intersect(interval{lo: x.lo, hi: y.hi}), y.intersect(interval{lo: x.lo, hi: y.hi})
	case ir.OpGt:
		ny, nx := refine(ir.OpLt, y, x)
		return nx, ny
	case ir.OpGe:
		ny, nx := refine(ir.OpLe, y, x)
		return nx, ny
	case ir.OpEq:
		both := x.intersect(y)
		return both, both
	case ir.OpNe:
		nx, ny := x, y
		if y.isPoint() {
			nx = excludeEnd(x, y.lo)
		}
		if x.isPoint() {
			ny = excludeEnd(y, x.lo)
		}
		return nx, ny
	}
	return x, y
}

// excludeEnd removes v from a if v is one of a's bounds.
func excludeEnd(a interval, v i128) interval {
	if a.empty {
		return a
	}
	one := fromI64(1)
	if a.lo == v && a.hi == v {
		return emptyIv
	}
	if a.lo == v {
		return interval{lo: a.lo.add(one), hi: a.hi}
	}
	if a.hi == v {
		return interval{lo: a.lo, hi: a.hi.sub(one)}
	}
	return a
}

// run computes ranges to a fixed point. It reports false if the iteration
// limit was hit (the caller then makes no use of the ranges).
func (ra *rangeAnalysis) run() bool {
	ra.widen = true
	converged := false
	for sweep := 0; sweep < 200; sweep++ {
		if !ra.sweep() {
			converged = true
			break
		}
	}
	if !converged {
		return false
	}
	ra.widen = false
	ra.narrowing = true
	for i := 0; i < 2; i++ {
		ra.sweep()
	}
	// The result must be a post-fixed point of the (sound) transfer
	// functions, which then over-approximates every execution. Confirm it
	// with ascending sweeps; if the state does not settle, give up.
	ra.narrowing = false
	for i := 0; i < 20; i++ {
		if !ra.sweep() {
			return true
		}
	}
	return false
}

// sweep evaluates every reachable block once; it reports whether any range
// changed.
func (ra *rangeAnalysis) sweep() bool {
	changed := false
	for _, b := range ra.g.RPO {
		nf := ra.blockFacts(b)
		if !factsEqual(ra.facts[b], nf) {
			changed = true
		}
		ra.setFacts(b, nf)
		for _, in := range b.Instrs {
			d := ir.Dst(in)
			if d == nil || !isIntLike(d.T) {
				continue
			}
			nv := ra.eval(in, b)
			old, had := ra.base[d]
			if !had {
				old = emptyIv
			}
			if _, isPhi := in.(*ir.Phi); isPhi {
				switch {
				case ra.narrowing:
					nv = nv.intersect(old)
					if nv.empty {
						nv = old
					}
				case !nv.within(old):
					ra.increases[d]++
					if ra.widen && ra.increases[d] > 2 && !old.empty {
						tr := typeRange(d.T)
						nv = nv.union(old)
						if nv.lo.cmp(old.lo) < 0 {
							nv.lo = tr.lo
						}
						if nv.hi.cmp(old.hi) > 0 {
							nv.hi = tr.hi
						}
					}
					nv = nv.union(old)
				}
			}
			if !nv.equal(old) {
				ra.base[d] = nv
				changed = true
			}
		}
	}
	return changed
}

func factsEqual(a, b map[*ir.Reg]interval) bool {
	if len(a) != len(b) {
		return false
	}
	for r, iv := range a {
		if jv, ok := b[r]; !ok || !iv.equal(jv) {
			return false
		}
	}
	return true
}

// eval computes the base range of an instruction's result in block b.
func (ra *rangeAnalysis) eval(in ir.Instr, b *ir.Block) interval {
	full := typeRange(ir.Dst(in).T)
	switch in := in.(type) {
	case *ir.Phi:
		res := emptyIv
		for _, e := range in.Edges {
			if !ra.g.Reachable(e.Pred) {
				continue
			}
			v, _ := ra.at(e.Val, e.Pred)
			if r, ok := e.Val.(*ir.Reg); ok {
				if ef := ra.edgeFacts(e.Pred, b); ef != nil {
					if iv, ok := ef[r]; ok {
						v = v.intersect(iv)
					}
				}
			}
			res = res.union(v)
		}
		return res.intersect(full)
	case *ir.Binary:
		t := in.X.Type()
		x, okx := ra.at(in.X, b)
		y, oky := ra.at(in.Y, b)
		if !okx || !oky {
			return full
		}
		if x.empty || y.empty {
			return emptyIv
		}
		if in.Op.IsCompare() {
			if v, ok := decideCmp(in.Op, x, y); ok {
				if v {
					return point(fromI64(1))
				}
				return point(fromI64(0))
			}
			return full
		}
		exact, ok := exactResult(in.Op, t, x, y)
		if !ok {
			return full
		}
		checked := (in.Op == ir.OpAdd || in.Op == ir.OpSub || in.Op == ir.OpMul) && !ra.wrap
		if exact.within(full) || checked {
			return exact.intersect(full)
		}
		return full
	case *ir.Unary:
		x, ok := ra.at(in.X, b)
		if !ok {
			return full
		}
		if x.empty {
			return emptyIv
		}
		if in.Op == ir.OpNeg {
			exact := ivNeg(x)
			if exact.within(full) || !ra.wrap {
				return exact.intersect(full)
			}
			return full
		}
		if in.X.Type().Kind == ir.TBool && x.isPoint() {
			return point(fromI64(1).sub(x.lo))
		}
		return full
	case *ir.Conv:
		switch in.Kind {
		case ir.ConvIntToInt, ir.ConvCharToInt, ir.ConvBoolToInt, ir.ConvU8ToChar:
			x, ok := ra.at(in.X, b)
			if !ok {
				return full
			}
			if x.empty {
				return emptyIv
			}
			if x.within(full) {
				return x
			}
		}
		return full
	}
	return full
}

// exactResult computes the mathematically exact interval of an integer
// operation (before any wrapping or trap). ok=false means "no useful bound".
func exactResult(op ir.Op, t ir.Type, x, y interval) (interval, bool) {
	if t.Kind != ir.TInt {
		if t.Kind == ir.TBool && (op == ir.OpAnd || op == ir.OpOr || op == ir.OpXor) {
			return interval{lo: fromI64(0), hi: fromI64(1)}, true
		}
		return interval{}, false
	}
	switch op {
	case ir.OpAdd, ir.OpAddWrap:
		return ivAdd(x, y), true
	case ir.OpSub, ir.OpSubWrap:
		return ivSub(x, y), true
	case ir.OpMul, ir.OpMulWrap:
		return ivMul(x, y), true
	case ir.OpDiv:
		if y.contains(i128{}) {
			return interval{}, false
		}
		return ivDiv(x, y, t.Signed), true
	case ir.OpRem:
		if y.contains(i128{}) {
			return interval{}, false
		}
		return ivRem(x, y), true
	case ir.OpAnd:
		switch {
		case x.lo.sign() >= 0 && y.lo.sign() >= 0:
			return interval{lo: fromI64(0), hi: min128(x.hi, y.hi)}, true
		case x.lo.sign() >= 0:
			return interval{lo: fromI64(0), hi: x.hi}, true
		case y.lo.sign() >= 0:
			return interval{lo: fromI64(0), hi: y.hi}, true
		}
	case ir.OpOr, ir.OpXor:
		if x.lo.sign() >= 0 && y.lo.sign() >= 0 {
			lim := bitLimit(max128(x.hi, y.hi))
			lo := fromI64(0)
			if op == ir.OpOr {
				lo = max128(x.lo, y.lo)
			}
			return interval{lo: lo, hi: lim}, true
		}
	case ir.OpShr:
		w := int64(t.Bits)
		if y.lo.sign() >= 0 && y.hi.cmp(fromI64(w-1)) <= 0 {
			s1, s2 := uint(y.lo.lo), uint(y.hi.lo)
			if x.lo.sign() >= 0 {
				return interval{lo: shr128(x.lo, s2), hi: shr128(x.hi, s1)}, true
			}
			if t.Signed {
				// Arithmetic shift is monotone in x; for fixed negative x it
				// increases with the amount, for non-negative x it decreases.
				c := []i128{shr128(x.lo, s1), shr128(x.lo, s2), shr128(x.hi, s1), shr128(x.hi, s2)}
				lo, hi := c[0], c[0]
				for _, v := range c[1:] {
					lo, hi = min128(lo, v), max128(hi, v)
				}
				return interval{lo: lo, hi: hi}, true
			}
		}
	case ir.OpShl:
		w := int64(t.Bits)
		if y.lo.sign() >= 0 && y.hi.cmp(fromI64(w-1)) <= 0 && x.lo.sign() >= 0 {
			hi, ok := x.hi.mul(pow2(uint(y.hi.lo)))
			if !ok {
				return interval{}, false
			}
			lo, _ := x.lo.mul(pow2(uint(y.lo.lo)))
			return interval{lo: lo, hi: hi}, true
		}
	}
	return interval{}, false
}

func pow2(n uint) i128 {
	if n >= 64 {
		return i128{hi: 1 << (n - 64)}
	}
	return fromU64(uint64(1) << n)
}

// shr128 is an arithmetic right shift of a value in the 64-bit domains.
func shr128(x i128, s uint) i128 {
	if x.sign() < 0 {
		return fromI64(x.toI64() >> s)
	}
	return fromU64(x.lo >> s)
}

// decideCmp returns the outcome of `x op y` if the ranges determine it.
func decideCmp(op ir.Op, x, y interval) (bool, bool) {
	if x.empty || y.empty {
		return false, false
	}
	lt := x.hi.cmp(y.lo) < 0  // always x < y
	ge := x.lo.cmp(y.hi) >= 0 // always x >= y
	le := x.hi.cmp(y.lo) <= 0 // always x <= y
	gt := x.lo.cmp(y.hi) > 0  // always x > y
	eq := x.isPoint() && y.isPoint() && x.lo == y.lo
	disjoint := x.hi.cmp(y.lo) < 0 || y.hi.cmp(x.lo) < 0
	switch op {
	case ir.OpLt:
		if lt {
			return true, true
		}
		if ge {
			return false, true
		}
	case ir.OpLe:
		if le {
			return true, true
		}
		if gt {
			return false, true
		}
	case ir.OpGt:
		if gt {
			return true, true
		}
		if le {
			return false, true
		}
	case ir.OpGe:
		if ge {
			return true, true
		}
		if lt {
			return false, true
		}
	case ir.OpEq:
		if eq {
			return true, true
		}
		if disjoint {
			return false, true
		}
	case ir.OpNe:
		if eq {
			return false, true
		}
		if disjoint {
			return true, true
		}
	}
	return false, false
}
