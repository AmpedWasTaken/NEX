package optimize

import (
	"math"

	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func float32bits(f float32) uint32 { return math.Float32bits(f) }
func float64bits(f float64) uint64 { return math.Float64bits(f) }

func init() {
	register(&Pass{
		Name:        "unreachable",
		Description: "delete blocks that cannot be reached from the entry block",
		Func: func(c *Context, f *ir.Func) bool {
			n := removeUnreachable(f)
			if n > 0 {
				f.Renumber()
				c.Changed(n)
			}
			return n > 0
		},
	})
	register(&Pass{
		Name:        "dse",
		Description: "dead store elimination: delete stores to slots that are never read, and stores overwritten before any read in the same block",
		Func:        deadStores,
	})
	register(&Pass{
		Name:        "mem2reg",
		Description: "promote scalar local slots to SSA registers, inserting phis at dominance frontiers (Cytron et al.)",
		Func:        mem2reg,
	})
}

// deadStores removes stores whose value can never be observed.
func deadStores(c *Context, f *ir.Func) bool {
	loaded := map[*ir.Local]bool{}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if l, ok := in.(*ir.Load); ok {
				loaded[l.Local] = true
			}
		}
	}
	n := 0
	for _, b := range f.Blocks {
		// Walking backwards, a store is dead if the slot is never loaded,
		// or if a later store in the same block overwrites it with no load
		// in between.
		overwritten := map[*ir.Local]bool{}
		dead := map[ir.Instr]bool{}
		for i := len(b.Instrs) - 1; i >= 0; i-- {
			switch in := b.Instrs[i].(type) {
			case *ir.Store:
				if in.Local.T.Kind == ir.TArray {
					continue
				}
				if !loaded[in.Local] || overwritten[in.Local] {
					dead[in] = true
				}
				overwritten[in.Local] = true
			case *ir.Load:
				delete(overwritten, in.Local)
			}
		}
		if len(dead) > 0 {
			n += deleteInstrs(b, func(in ir.Instr) bool { return dead[in] })
		}
	}
	// Slots that are no longer accessed at all are dropped.
	used := map[*ir.Local]bool{}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			switch in := in.(type) {
			case *ir.Load:
				used[in.Local] = true
			case *ir.Store:
				used[in.Local] = true
			case *ir.IndexLoad:
				used[in.Local] = true
			case *ir.IndexStore:
				used[in.Local] = true
			}
		}
	}
	keep := f.Locals[:0]
	for _, l := range f.Locals {
		if used[l] {
			keep = append(keep, l)
		}
	}
	n += len(f.Locals) - len(keep)
	f.Locals = keep
	c.Changed(n)
	return n > 0
}

// mem2reg promotes scalar local slots to SSA form. Array slots retain their
// storage because indexed writes are partial updates. The algorithm is the
// classic one: place phis at the iterated dominance frontier of the blocks
// that store to a slot (only for slots live across blocks), then rename by
// walking the dominator tree with a stack of current values per slot.
func mem2reg(c *Context, f *ir.Func) bool {
	if len(f.Locals) == 0 {
		return false
	}
	if removeUnreachable(f) > 0 {
		f.Renumber()
	}
	g := ir.NewCFG(f)
	df := g.Frontiers()

	// Slots read in some block before being written there need phis
	// (semi-pruned SSA); slots used only within single blocks do not.
	global := map[*ir.Local]bool{}
	defBlocks := map[*ir.Local][]*ir.Block{}
	firstStore := map[*ir.Local]ir.At{}
	for _, b := range f.Blocks {
		written := map[*ir.Local]bool{}
		for _, in := range b.Instrs {
			switch in := in.(type) {
			case *ir.Load:
				if in.Local.T.Kind == ir.TArray {
					continue
				}
				if !written[in.Local] {
					global[in.Local] = true
				}
			case *ir.Store:
				if in.Local.T.Kind == ir.TArray {
					continue
				}
				if !written[in.Local] {
					defBlocks[in.Local] = append(defBlocks[in.Local], b)
				}
				written[in.Local] = true
				if _, ok := firstStore[in.Local]; !ok {
					firstStore[in.Local] = in.At
				}
			}
		}
	}

	// Phi placement.
	phiFor := map[*ir.Phi]*ir.Local{}
	placed := map[*ir.Block]map[*ir.Local]*ir.Phi{}
	newPhis := map[*ir.Block][]*ir.Phi{}
	for _, l := range f.Locals { // slice order: deterministic
		if !global[l] {
			continue
		}
		work := append([]*ir.Block(nil), defBlocks[l]...)
		inWork := map[*ir.Block]bool{}
		for _, b := range work {
			inWork[b] = true
		}
		for len(work) > 0 {
			b := work[len(work)-1]
			work = work[:len(work)-1]
			for _, d := range df[b] {
				if placed[d] == nil {
					placed[d] = map[*ir.Local]*ir.Phi{}
				}
				if placed[d][l] != nil {
					continue
				}
				phi := &ir.Phi{At: firstStore[l], Dst: f.NewReg(l.T)}
				placed[d][l] = phi
				phiFor[phi] = l
				newPhis[d] = append(newPhis[d], phi)
				if !inWork[d] {
					inWork[d] = true
					work = append(work, d)
				}
			}
		}
	}

	// Renaming.
	stacks := map[*ir.Local][]ir.Value{}
	current := func(l *ir.Local) ir.Value {
		s := stacks[l]
		if len(s) == 0 {
			return zeroConst(l.T)
		}
		return s[len(s)-1]
	}
	repl := map[*ir.Reg]ir.Value{}
	resolve := func(v ir.Value) ir.Value {
		for {
			r, ok := v.(*ir.Reg)
			if !ok {
				return v
			}
			n, ok := repl[r]
			if !ok {
				return v
			}
			v = n
		}
	}
	type frame struct {
		b      *ir.Block
		pushed []*ir.Local
		done   bool
	}
	stack := []*frame{{b: f.Blocks[0]}}
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		if fr.done {
			for _, l := range fr.pushed {
				stacks[l] = stacks[l][:len(stacks[l])-1]
			}
			stack = stack[:len(stack)-1]
			continue
		}
		fr.done = true
		b := fr.b
		for _, phi := range newPhis[b] {
			l := phiFor[phi]
			stacks[l] = append(stacks[l], phi.Dst)
			fr.pushed = append(fr.pushed, l)
		}
		kept := b.Instrs[:0]
		for _, in := range b.Instrs {
			switch in := in.(type) {
			case *ir.Load:
				if in.Local.T.Kind == ir.TArray {
					break
				}
				repl[in.Dst] = current(in.Local)
				continue
			case *ir.Store:
				if in.Local.T.Kind == ir.TArray {
					break
				}
				stacks[in.Local] = append(stacks[in.Local], resolve(in.Val))
				fr.pushed = append(fr.pushed, in.Local)
				continue
			}
			kept = append(kept, in)
		}
		b.Instrs = kept
		for _, s := range g.Succs[b] {
			for _, phi := range newPhis[s] {
				phi.Edges = append(phi.Edges, ir.PhiEdge{Pred: b, Val: current(phiFor[phi])})
			}
		}
		children := g.DomChildren(b)
		for i := len(children) - 1; i >= 0; i-- {
			stack = append(stack, &frame{b: children[i]})
		}
	}
	// Insert the phis ahead of any existing phis' successors' instructions,
	// in local order, and rewrite all uses of removed loads.
	for _, b := range f.Blocks {
		if ps := newPhis[b]; len(ps) > 0 {
			ins := make([]ir.Instr, 0, len(ps)+len(b.Instrs))
			for _, p := range ps {
				ins = append(ins, p)
			}
			b.Instrs = append(ins, b.Instrs...)
		}
	}
	ir.Substitute(f, repl)
	kept := f.Locals[:0]
	for _, l := range f.Locals {
		if l.T.Kind == ir.TArray {
			kept = append(kept, l)
		}
	}
	n := len(f.Locals) - len(kept)
	f.Locals = kept
	c.Changed(n)
	if n > 0 && c.RemarksOn() {
		c.Remark(Applied, "slots-promoted", f, ir.At{Span: f.Span}, itoa(n)+" local slot(s) promoted to registers", "", nil)
	}
	return n > 0
}
