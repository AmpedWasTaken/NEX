package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name: "licm",
		Description: "loop-invariant code motion: give each loop a preheader and move computations whose operands do not change in the loop " +
			"and that cannot trap (or are proven safe) out of it, innermost loops first",
		Func: licm,
	})
}

// ensurePreheader returns a block outside l whose only successor is l's
// header and which is the header's only predecessor from outside the loop,
// creating one if needed.
func ensurePreheader(f *ir.Func, g *ir.CFG, l *ir.Loop) *ir.Block {
	h := l.Header
	var outside []*ir.Block
	for _, p := range g.Preds[h] {
		if !l.Contains(p) {
			outside = append(outside, p)
		}
	}
	if len(outside) == 1 && len(uniqueSuccs(outside[0])) == 1 {
		return outside[0]
	}
	ph := &ir.Block{ID: -1, Label: "preheader", Term: &ir.Jump{At: ir.At{Span: h.Term.Pos()}, Target: h}}
	isOut := map[*ir.Block]bool{}
	for _, p := range outside {
		isOut[p] = true
		for _, slot := range succSlots(p) {
			if *slot == h {
				*slot = ph
			}
		}
	}
	for _, phi := range phis(h) {
		var out, in []ir.PhiEdge
		for _, e := range phi.Edges {
			if isOut[e.Pred] {
				out = append(out, e)
			} else {
				in = append(in, e)
			}
		}
		var v ir.Value
		if len(out) == 1 {
			v = out[0].Val
		} else {
			np := &ir.Phi{At: phi.At, Dst: f.NewReg(phi.Dst.T), Edges: out}
			ph.Instrs = append(ph.Instrs, np)
			v = np.Dst
		}
		phi.Edges = append(in, ir.PhiEdge{Pred: ph, Val: v})
	}
	// Place the preheader just before the header (readability only).
	pos := 0
	for i, b := range f.Blocks {
		if b == h {
			pos = i
			break
		}
	}
	f.Blocks = append(f.Blocks[:pos], append([]*ir.Block{ph}, f.Blocks[pos:]...)...)
	f.Renumber()
	return ph
}

// licm hoists invariant, non-trapping computations to loop preheaders.
// Moving an instruction earlier is only valid if executing it when the
// original would not have run is harmless: so pure, non-trapping
// instructions only. Checked arithmetic that range analysis proved safe
// qualifies; unproven checked arithmetic does not (it could trap before
// the loop runs, or in an iteration that never happens).
func licm(c *Context, f *ir.Func) bool {
	total := 0
	for round := 0; round < 8; round++ {
		g := ir.NewCFG(f)
		loops := g.Loops()
		if len(loops) == 0 {
			break
		}
		// Innermost first.
		moved := 0
		created := false
		for i := len(loops) - 1; i >= 0 && !created; i-- {
			l := loops[i]
			nb := len(f.Blocks)
			ph := ensurePreheader(f, g, l)
			if len(f.Blocks) != nb {
				created = true // CFG changed: recompute before the next loop
			}
			defIn := map[*ir.Reg]bool{}
			for _, b := range f.Blocks {
				if l.Contains(b) {
					for _, in := range b.Instrs {
						if d := ir.Dst(in); d != nil {
							defIn[d] = true
						}
					}
				}
			}
			for changed := true; changed; {
				changed = false
				for _, b := range g.RPO {
					if !l.Contains(b) {
						continue
					}
					b.Instrs = filterHoist(b, func(in ir.Instr) bool {
						switch in.(type) {
						case *ir.Binary, *ir.Unary, *ir.Conv:
						default:
							return false
						}
						if ir.HasSideEffects(in, c.Wrap) {
							return false
						}
						inv := true
						ir.Operands(in, func(p *ir.Value) {
							if r, ok := (*p).(*ir.Reg); ok && defIn[r] {
								inv = false
							}
						})
						if !inv {
							return false
						}
						ph.Instrs = append(ph.Instrs, in)
						delete(defIn, ir.Dst(in))
						if c.RemarksOn() {
							c.Remark(Applied, "hoisted", f, ir.At{Span: in.Pos()}, "loop-invariant "+kindName(in)+" moved out of the loop", "",
								map[string]string{"loop_line": itoa(lineOf(c, l.Header))})
						}
						moved++
						changed = true
						return true
					})
				}
			}
		}
		total += moved
		if !created && moved == 0 {
			break
		}
		if created {
			total++
		}
	}
	c.Changed(total)
	return total > 0
}

// filterHoist removes the instructions for which take returns true.
func filterHoist(b *ir.Block, take func(ir.Instr) bool) []ir.Instr {
	out := b.Instrs[:0]
	for _, in := range b.Instrs {
		if _, ok := in.(*ir.Phi); ok || !take(in) {
			out = append(out, in)
		}
	}
	return out
}

func kindName(in ir.Instr) string {
	switch in := in.(type) {
	case *ir.Binary:
		return in.Op.String()
	case *ir.Unary:
		return in.Op.String()
	case *ir.Conv:
		return in.Kind.String()
	}
	return "instruction"
}

func lineOf(c *Context, b *ir.Block) int {
	if c.Mod.File == nil || b.Term == nil {
		return 0
	}
	sp := b.Term.Pos()
	if len(b.Instrs) > 0 {
		sp = b.Instrs[0].Pos()
	}
	return c.Mod.File.Position(sp.Start).Line
}

// InductionVar is a basic induction variable: a header phi that starts at
// Init on entry and changes by the constant Step on every back edge.
type InductionVar struct {
	Reg  *ir.Reg
	Init ir.Value
	Step int64
	Op   string // the update instruction, e.g. "add.wrap"
}

// InductionVars finds the basic induction variables of a loop.
func InductionVars(g *ir.CFG, l *ir.Loop) []InductionVar {
	defs := map[*ir.Reg]ir.Instr{}
	for b := range l.Blocks {
		for _, in := range b.Instrs {
			if d := ir.Dst(in); d != nil {
				defs[d] = in
			}
		}
	}
	var out []InductionVar
	for _, phi := range phis(l.Header) {
		if phi.Dst.T.Kind != ir.TInt {
			continue
		}
		var init ir.Value
		step := int64(0)
		var opName string
		ok := true
		for _, e := range phi.Edges {
			if !l.Contains(e.Pred) {
				if init != nil && !sameValue(init, e.Val) {
					ok = false
				}
				init = e.Val
				continue
			}
			r, isReg := e.Val.(*ir.Reg)
			bin, isBin := defs[r].(*ir.Binary)
			if !isReg || !isBin || bin.X != phi.Dst {
				ok = false
				break
			}
			k, isK := bin.Y.(*ir.Const)
			if !isK {
				ok = false
				break
			}
			s := ir.SignExtend(ir.ConstVal(k).I, k.T.Bits)
			if !k.T.Signed {
				s = int64(ir.ConstVal(k).I)
			}
			switch bin.Op {
			case ir.OpAdd, ir.OpAddWrap:
			case ir.OpSub, ir.OpSubWrap:
				s = -s
			default:
				ok = false
			}
			if step != 0 && s != step {
				ok = false
			}
			step = s
			opName = bin.Op.String()
		}
		if ok && init != nil && step != 0 {
			out = append(out, InductionVar{Reg: phi.Dst, Init: init, Step: step, Op: opName})
		}
	}
	return out
}
