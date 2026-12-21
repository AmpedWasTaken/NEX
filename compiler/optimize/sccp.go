package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name:        "sccp",
		Description: "sparse conditional constant propagation (Wegman-Zadeck): folds constants through phis and branches, deletes code on branches that are never taken",
		Func:        sccp,
	})
	register(&Pass{
		Name:        "dce",
		Description: "dead code elimination: delete instructions (including phi cycles) whose results are unused and that cannot trap or have other effects",
		Func:        dce,
	})
}

// foldInstr evaluates a pure instruction whose operands are all constant.
// It returns nil when the instruction is not foldable or when it would trap
// (a trapping instruction is left in place so that it panics at run time,
// at its own source location).
func foldInstr(in ir.Instr, wrap bool, ops []*ir.Const) *ir.Const {
	switch in := in.(type) {
	case *ir.Binary:
		t := in.X.Type()
		if t.Kind == ir.TFloat && in.Op == ir.OpRem {
			return nil // fmod is left to the target's libm
		}
		v, trap := ir.EvalBinary(in.Op, t, ir.ConstVal(ops[0]), ir.ConstVal(ops[1]), wrap)
		if trap != ir.NoTrap {
			return nil
		}
		return ir.MakeConst(in.Dst.T, v)
	case *ir.Unary:
		v, trap := ir.EvalUnary(in.Op, in.X.Type(), ir.ConstVal(ops[0]), wrap)
		if trap != ir.NoTrap {
			return nil
		}
		return ir.MakeConst(in.Dst.T, v)
	case *ir.Conv:
		return ir.MakeConst(in.Dst.T, ir.EvalConv(in.Kind, in.X.Type(), in.Dst.T, ir.ConstVal(ops[0])))
	}
	return nil
}

type latKind uint8

const (
	latTop latKind = iota // no value seen yet
	latConst
	latBottom // not a constant
)

type lat struct {
	k latKind
	c *ir.Const
}

func sccp(c *Context, f *ir.Func) bool {
	du := ir.NewDefUse(f)
	vals := make(map[*ir.Reg]lat)
	for _, p := range f.Params {
		vals[p.Reg] = lat{k: latBottom}
	}
	execBlock := map[*ir.Block]bool{}
	type edge struct{ from, to *ir.Block }
	execEdge := map[edge]bool{}
	var cfgWork []edge
	var ssaWork []*ir.Reg

	get := func(v ir.Value) lat {
		switch v := v.(type) {
		case *ir.Const:
			return lat{k: latConst, c: v}
		case *ir.Reg:
			return vals[v]
		}
		return lat{k: latBottom}
	}
	set := func(r *ir.Reg, l lat) {
		old := vals[r]
		if old.k == l.k && (l.k != latConst || sameValue(old.c, l.c)) {
			return
		}
		if old.k == latBottom || (old.k == latConst && l.k == latTop) {
			return // lattice values only go down
		}
		if old.k == latConst && l.k == latConst {
			l = lat{k: latBottom} // two different constants
		}
		vals[r] = l
		ssaWork = append(ssaWork, r)
	}
	evalPhi := func(b *ir.Block, phi *ir.Phi) {
		res := lat{k: latTop}
		for _, e := range phi.Edges {
			if !execEdge[edge{e.Pred, b}] {
				continue
			}
			v := get(e.Val)
			switch {
			case v.k == latBottom:
				res = v
			case v.k == latConst && res.k == latTop:
				res = v
			case v.k == latConst && res.k == latConst && !sameValue(v.c, res.c):
				res = lat{k: latBottom}
			}
			if res.k == latBottom {
				break
			}
		}
		set(phi.Dst, res)
	}
	evalInstr := func(b *ir.Block, in ir.Instr) {
		if phi, ok := in.(*ir.Phi); ok {
			evalPhi(b, phi)
			return
		}
		dst := ir.Dst(in)
		if dst == nil {
			return
		}
		switch in.(type) {
		case *ir.Binary, *ir.Unary, *ir.Conv:
		default:
			set(dst, lat{k: latBottom}) // loads, calls
			return
		}
		var ops []*ir.Const
		anyTop := false
		bottom := false
		ir.Operands(in, func(p *ir.Value) {
			l := get(*p)
			switch l.k {
			case latTop:
				anyTop = true
			case latBottom:
				bottom = true
			default:
				ops = append(ops, l.c)
			}
		})
		switch {
		case bottom:
			set(dst, lat{k: latBottom})
		case anyTop:
			// wait for the operands
		default:
			if k := foldInstr(in, c.Wrap, ops); k != nil {
				set(dst, lat{k: latConst, c: k})
			} else {
				set(dst, lat{k: latBottom})
			}
		}
	}
	addEdge := func(from, to *ir.Block) {
		if !execEdge[edge{from, to}] {
			cfgWork = append(cfgWork, edge{from, to})
		}
	}
	evalTerm := func(b *ir.Block) {
		switch t := b.Term.(type) {
		case *ir.Jump:
			addEdge(b, t.Target)
		case *ir.Branch:
			l := get(t.Cond)
			switch l.k {
			case latConst:
				if l.c.Int != 0 {
					addEdge(b, t.Then)
				} else {
					addEdge(b, t.Else)
				}
			case latBottom:
				addEdge(b, t.Then)
				addEdge(b, t.Else)
			}
		}
	}

	entry := f.Blocks[0]
	execBlock[entry] = true
	for _, in := range entry.Instrs {
		evalInstr(entry, in)
	}
	evalTerm(entry)
	for {
		for len(cfgWork) > 0 || len(ssaWork) > 0 {
			for len(cfgWork) > 0 {
				e := cfgWork[len(cfgWork)-1]
				cfgWork = cfgWork[:len(cfgWork)-1]
				if execEdge[e] {
					continue
				}
				execEdge[e] = true
				if execBlock[e.to] {
					for _, phi := range phis(e.to) {
						evalPhi(e.to, phi)
					}
					continue
				}
				execBlock[e.to] = true
				for _, in := range e.to.Instrs {
					evalInstr(e.to, in)
				}
				evalTerm(e.to)
			}
			for len(ssaWork) > 0 {
				r := ssaWork[len(ssaWork)-1]
				ssaWork = ssaWork[:len(ssaWork)-1]
				for _, u := range du.Uses[r] {
					if !execBlock[u.Block] {
						continue
					}
					if u.Instr == nil {
						evalTerm(u.Block)
					} else {
						evalInstr(u.Block, u.Instr)
					}
				}
			}
		}
		// A branch whose condition is still unknown (cannot happen for
		// verified IR, where every value in reachable code has a defining
		// instruction) is treated as unknown in both directions, so that
		// no reachable block is deleted.
		stuck := false
		for _, b := range f.Blocks {
			if br, ok := b.Term.(*ir.Branch); ok && execBlock[b] {
				if r, ok := br.Cond.(*ir.Reg); ok && vals[r].k == latTop {
					vals[r] = lat{k: latBottom}
					ssaWork = append(ssaWork, r)
					stuck = true
				}
			}
		}
		if !stuck {
			break
		}
	}

	changes := 0
	// Replace constant registers and delete their (pure) definitions.
	repl := map[*ir.Reg]ir.Value{}
	for _, b := range f.Blocks {
		if !execBlock[b] {
			continue
		}
		changes += deleteInstrs(b, func(in ir.Instr) bool {
			d := ir.Dst(in)
			if d == nil {
				return false
			}
			l := vals[d]
			if l.k != latConst {
				return false
			}
			switch in.(type) {
			case *ir.Phi, *ir.Binary, *ir.Unary, *ir.Conv:
				repl[d] = l.c
				return true
			}
			return false
		})
	}
	// Branches with one executable successor become jumps.
	for _, b := range f.Blocks {
		if !execBlock[b] {
			continue
		}
		br, ok := b.Term.(*ir.Branch)
		if !ok || br.Then == br.Else {
			continue
		}
		thenOK, elseOK := execEdge[edge{b, br.Then}], execEdge[edge{b, br.Else}]
		if thenOK != elseOK {
			target := br.Then
			if elseOK {
				target = br.Else
			}
			if c.RemarksOn() {
				c.Remark(Applied, "branch-folded", f, br.At, "condition is constant; branch replaced by a jump", "", nil)
			}
			setJump(b, target)
			changes++
		}
	}
	ir.Substitute(f, repl)
	// Delete never-executed blocks.
	keep := f.Blocks[:0]
	var dead []*ir.Block
	for _, b := range f.Blocks {
		if execBlock[b] {
			keep = append(keep, b)
		} else {
			dead = append(dead, b)
		}
	}
	for _, d := range dead {
		for _, s := range uniqueSuccs(d) {
			if execBlock[s] {
				removePhiEdges(s, d)
			}
		}
	}
	f.Blocks = keep
	changes += len(dead)
	if len(dead) > 0 {
		f.Renumber()
	}
	if len(repl) > 0 && c.RemarksOn() {
		c.Remark(Applied, "constants-propagated", f, ir.At{Span: f.Span}, itoa(len(repl))+" value(s) replaced by constants", "", nil)
	}
	c.Changed(changes)
	return changes > 0
}

// dce deletes instructions whose results are unused and that have no side
// effects. Liveness starts from instructions with effects (stores, prints,
// calls, possible traps) and terminators, and flows to operands, so unused
// cycles of phis are deleted too.
func dce(c *Context, f *ir.Func) bool {
	live := map[ir.Instr]bool{}
	defOf := map[*ir.Reg]ir.Instr{}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if d := ir.Dst(in); d != nil {
				defOf[d] = in
			}
		}
	}
	var work []ir.Instr
	mark := func(v ir.Value) {
		if r, ok := v.(*ir.Reg); ok {
			if d, ok := defOf[r]; ok && !live[d] {
				live[d] = true
				work = append(work, d)
			}
		}
	}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if ir.HasSideEffects(in, c.Wrap) {
				live[in] = true
				work = append(work, in)
			}
		}
		ir.TermOperands(b.Term, func(p *ir.Value) { mark(*p) })
	}
	for len(work) > 0 {
		in := work[len(work)-1]
		work = work[:len(work)-1]
		ir.Operands(in, func(p *ir.Value) { mark(*p) })
	}
	n := 0
	for _, b := range f.Blocks {
		n += deleteInstrs(b, func(in ir.Instr) bool { return !live[in] })
	}
	c.Changed(n)
	return n > 0
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
