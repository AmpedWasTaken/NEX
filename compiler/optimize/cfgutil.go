package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

// Helpers for editing control flow while keeping phis consistent: whenever
// an edge P -> B disappears, B's phis lose their incoming value from P.

// removePhiEdges deletes, from every phi of b, the edge from pred.
func removePhiEdges(b, pred *ir.Block) {
	for _, in := range b.Instrs {
		phi, ok := in.(*ir.Phi)
		if !ok {
			return
		}
		out := phi.Edges[:0]
		for _, e := range phi.Edges {
			if e.Pred != pred {
				out = append(out, e)
			}
		}
		phi.Edges = out
	}
}

// renamePhiPred replaces pred old by new in b's phis.
func renamePhiPred(b, old, new *ir.Block) {
	for _, in := range b.Instrs {
		phi, ok := in.(*ir.Phi)
		if !ok {
			return
		}
		for i := range phi.Edges {
			if phi.Edges[i].Pred == old {
				phi.Edges[i].Pred = new
			}
		}
	}
}

// phis returns the leading phis of b.
func phis(b *ir.Block) []*ir.Phi {
	var out []*ir.Phi
	for _, in := range b.Instrs {
		phi, ok := in.(*ir.Phi)
		if !ok {
			break
		}
		out = append(out, phi)
	}
	return out
}

// numPhis counts the leading phis of b.
func numPhis(b *ir.Block) int {
	n := 0
	for _, in := range b.Instrs {
		if _, ok := in.(*ir.Phi); !ok {
			break
		}
		n++
	}
	return n
}

// setJump replaces b's terminator by a jump to target, removing b from the
// phis of successors that are no longer reached.
func setJump(b, target *ir.Block) {
	for _, s := range uniqueSuccs(b) {
		if s != target {
			removePhiEdges(s, b)
		}
	}
	b.Term = &ir.Jump{At: ir.At{Span: b.Term.Pos()}, Target: target}
}

func uniqueSuccs(b *ir.Block) []*ir.Block {
	ss := ir.Successors(b.Term)
	if len(ss) == 2 && ss[0] == ss[1] {
		return ss[:1]
	}
	return ss
}

// removeUnreachable deletes blocks that cannot be reached from the entry
// and returns how many were removed.
func removeUnreachable(f *ir.Func) int {
	g := ir.NewCFG(f)
	if len(g.RPO) == len(f.Blocks) {
		return 0
	}
	keep := f.Blocks[:0]
	var dead []*ir.Block
	for _, b := range f.Blocks {
		if g.Reachable(b) {
			keep = append(keep, b)
		} else {
			dead = append(dead, b)
		}
	}
	for _, d := range dead {
		for _, s := range uniqueSuccs(d) {
			if g.Reachable(s) {
				removePhiEdges(s, d)
			}
		}
	}
	f.Blocks = keep
	return len(dead)
}

// zeroConst is the value a promoted slot has before any store: the zero of
// its type. (Lowering never reads a slot before writing it; this only makes
// the result well defined.)
func zeroConst(t ir.Type) *ir.Const { return &ir.Const{T: t} }

func isConst(v ir.Value) (*ir.Const, bool) {
	c, ok := v.(*ir.Const)
	return c, ok
}

// sameValue reports whether two operands are the same register or equal
// constants.
func sameValue(a, b ir.Value) bool {
	if a == b {
		return true
	}
	ca, ok1 := a.(*ir.Const)
	cb, ok2 := b.(*ir.Const)
	if !ok1 || !ok2 || ca.T != cb.T {
		return false
	}
	switch ca.T.Kind {
	case ir.TFloat:
		// Compare bit patterns: 0.0 and -0.0 differ, NaN equals itself.
		return floatBits(ca) == floatBits(cb)
	case ir.TStr:
		return ca.Str == cb.Str
	}
	return ir.ConstVal(ca).I == ir.ConstVal(cb).I
}

func floatBits(c *ir.Const) uint64 {
	v := ir.ConstVal(c).F
	if c.T.Bits == 32 {
		return uint64(float32bits(float32(v)))
	}
	return float64bits(v)
}

// deleteInstrs removes instructions for which drop returns true.
func deleteInstrs(b *ir.Block, drop func(ir.Instr) bool) int {
	out := b.Instrs[:0]
	n := 0
	for _, in := range b.Instrs {
		if drop(in) {
			n++
			continue
		}
		out = append(out, in)
	}
	for i := len(out); i < len(b.Instrs); i++ {
		b.Instrs[i] = nil
	}
	b.Instrs = out
	return n
}
