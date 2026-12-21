package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name: "simplifycfg",
		Description: "control-flow simplification: fold branches on constants and branches whose targets are equal, " +
			"bypass empty forwarding blocks, thread branches on phis of constants (short-circuit && and ||), " +
			"merge a block into its only predecessor, and delete unreachable blocks",
		Func: simplifyCFG,
	})
}

func simplifyCFG(c *Context, f *ir.Func) bool {
	total := 0
	for {
		n := 0
		n += foldBranches(c, f)
		n += threadPhiBranches(c, f)
		n += bypassEmpty(f)
		n += mergeBlocks(f)
		n += removeUnreachable(f)
		total += n
		if n == 0 {
			break
		}
	}
	if total > 0 {
		f.Renumber()
	}
	c.Changed(total)
	return total > 0
}

// foldBranches turns branches on constants, and branches whose two targets
// are the same block, into jumps.
func foldBranches(c *Context, f *ir.Func) int {
	n := 0
	for _, b := range f.Blocks {
		br, ok := b.Term.(*ir.Branch)
		if !ok {
			continue
		}
		if br.Then == br.Else {
			b.Term = &ir.Jump{At: br.At, Target: br.Then}
			n++
			continue
		}
		if k, ok := isConst(br.Cond); ok {
			target := br.Else
			if k.Int&1 != 0 {
				target = br.Then
			}
			if c.RemarksOn() {
				c.Remark(Applied, "branch-folded", f, br.At, "condition is constant; branch replaced by a jump", "", nil)
			}
			setJump(b, target)
			n++
		}
	}
	return n
}

// predecessors builds the predecessor lists (with duplicates removed).
func predecessors(f *ir.Func) map[*ir.Block][]*ir.Block {
	preds := map[*ir.Block][]*ir.Block{}
	for _, b := range f.Blocks {
		for _, s := range uniqueSuccs(b) {
			preds[s] = append(preds[s], b)
		}
	}
	return preds
}

// bypassEmpty retargets edges that go to an empty block J (no
// instructions, ends in a jump to T) directly to T. If T has phis, the edge
// from J is duplicated for the new predecessor, which requires that the new
// predecessor is not already a predecessor of T.
func bypassEmpty(f *ir.Func) int {
	n := 0
	entry := f.Blocks[0]
	for _, b := range f.Blocks {
		for _, slot := range succSlots(b) {
			j := *slot
			if j == entry || j == b || len(j.Instrs) != 0 {
				continue
			}
			jmp, ok := j.Term.(*ir.Jump)
			if !ok || jmp.Target == j {
				continue
			}
			t := jmp.Target
			if numPhis(t) > 0 {
				if isSucc(b, t) {
					continue
				}
				// b keeps j as a successor through its other slot?
				if br, ok := b.Term.(*ir.Branch); ok && br.Then == br.Else {
					continue
				}
				for _, phi := range phis(t) {
					for _, e := range phi.Edges {
						if e.Pred == j {
							phi.Edges = append(phi.Edges, ir.PhiEdge{Pred: b, Val: e.Val})
							break
						}
					}
				}
			}
			*slot = t
			// If b no longer reaches j at all, j loses b as predecessor.
			if !isSucc(b, j) {
				removePhiEdges(j, b) // j has no phis; kept for clarity
			}
			// Remove j's phi-edge contribution to t if j became unreachable
			// is handled by removeUnreachable.
			n++
		}
	}
	return n
}

// succSlots returns pointers to the successor fields of b's terminator.
func succSlots(b *ir.Block) []**ir.Block {
	switch t := b.Term.(type) {
	case *ir.Jump:
		return []**ir.Block{&t.Target}
	case *ir.Branch:
		if t.Then == t.Else {
			return []**ir.Block{&t.Then, &t.Else}
		}
		return []**ir.Block{&t.Then, &t.Else}
	}
	return nil
}

func isSucc(b, s *ir.Block) bool {
	for _, x := range ir.Successors(b.Term) {
		if x == s {
			return true
		}
	}
	return false
}

// mergeBlocks appends a block S to its only predecessor B when B ends in a
// jump to S and S is B's only successor.
func mergeBlocks(f *ir.Func) int {
	preds := predecessors(f)
	n := 0
	removed := map[*ir.Block]bool{}
	for _, b := range f.Blocks {
		if removed[b] {
			continue
		}
		for {
			jmp, ok := b.Term.(*ir.Jump)
			if !ok {
				break
			}
			s := jmp.Target
			if s == b || s == f.Blocks[0] || len(preds[s]) != 1 || removed[s] {
				break
			}
			// S's phis have a single edge (from b): they are copies.
			repl := map[*ir.Reg]ir.Value{}
			k := 0
			for _, in := range s.Instrs {
				phi, ok := in.(*ir.Phi)
				if !ok {
					break
				}
				repl[phi.Dst] = phi.Edges[0].Val
				k++
			}
			b.Instrs = append(b.Instrs, s.Instrs[k:]...)
			b.Term = s.Term
			for _, t := range uniqueSuccs(s) {
				renamePhiPred(t, s, b)
				for i, p := range preds[t] {
					if p == s {
						preds[t][i] = b
					}
				}
			}
			s.Instrs, s.Term = nil, &ir.Unreachable{}
			removed[s] = true
			ir.Substitute(f, repl)
			n++
		}
	}
	if n > 0 {
		keep := f.Blocks[:0]
		for _, b := range f.Blocks {
			if !removed[b] {
				keep = append(keep, b)
			}
		}
		f.Blocks = keep
	}
	return n
}

// threadPhiBranches handles the pattern produced by short-circuit operators
// after slot promotion:
//
//	J:  %p = phi [P1: true], [P2: %x]
//	    branch %p, T, F
//
// A predecessor whose incoming value is a constant jumps straight to T or
// F. This applies when J contains only phis, the phis are used only by J's
// branch, and T and F have no phis.
func threadPhiBranches(c *Context, f *ir.Func) int {
	du := ir.NewDefUse(f)
	n := 0
	for _, j := range f.Blocks {
		br, ok := j.Term.(*ir.Branch)
		if !ok || j == f.Blocks[0] {
			continue
		}
		ps := phis(j)
		if len(ps) == 0 || len(ps) != len(j.Instrs) {
			continue
		}
		cond, ok := br.Cond.(*ir.Reg)
		if !ok {
			continue
		}
		var cp *ir.Phi
		usedOutside := false
		for _, p := range ps {
			if p.Dst == cond {
				cp = p
			}
			for _, u := range du.Uses[p.Dst] {
				if u.Block != j || u.Instr != nil {
					usedOutside = true
				}
			}
		}
		if cp == nil || usedOutside || numPhis(br.Then) > 0 || numPhis(br.Else) > 0 || br.Then == j || br.Else == j {
			continue
		}
		for _, e := range append([]ir.PhiEdge(nil), cp.Edges...) {
			k, ok := isConst(e.Val)
			if !ok {
				continue
			}
			target := br.Else
			if k.Int&1 != 0 {
				target = br.Then
			}
			for _, slot := range succSlots(e.Pred) {
				if *slot == j {
					*slot = target
				}
			}
			removePhiEdges(j, e.Pred)
			n++
		}
		if n > 0 && c.RemarksOn() {
			c.Remark(Applied, "branch-threaded", f, br.At, "branch on a constant-valued phi threaded to its target", "", nil)
		}
	}
	return n
}
