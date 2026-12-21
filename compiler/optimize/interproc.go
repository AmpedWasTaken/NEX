package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name: "tailrec",
		Description: "turn self-recursive tail calls (`return f(...)` as the last action) into a loop back to the start of the function; " +
			"explains recursive calls that are not in tail position",
		Func: tailRecursion,
	})
	register(&Pass{
		Name: "ipcp",
		Description: "interprocedural constant propagation: a parameter that receives the same constant at every call site becomes that constant, " +
			"and the result of a function that always returns the same constant is replaced by it at call sites",
		Module: ipcp,
	})
}

// tailRecursion rewrites
//
//	bbN: ... %r = call @f(a, b); ret %r
//
// into a jump to a loop header that takes a and b as the new parameter
// values. The function gets a new, empty entry block that jumps to the old
// entry, which receives one phi per parameter. Behavior is unchanged except
// that deep recursion no longer uses stack space.
func tailRecursion(c *Context, f *ir.Func) bool {
	type site struct {
		b    *ir.Block
		call *ir.Call
	}
	var sites []site
	for _, b := range f.Blocks {
		n := len(b.Instrs)
		if n == 0 {
			continue
		}
		call, ok := b.Instrs[n-1].(*ir.Call)
		if !ok || call.Func != f {
			continue
		}
		ret, ok := b.Term.(*ir.Ret)
		if !ok {
			continue
		}
		if (ret.Val == nil && call.Dst == nil) || (call.Dst != nil && ret.Val == call.Dst) {
			sites = append(sites, site{b, call})
		}
	}
	if c.RemarksOn() {
		tail := map[*ir.Call]bool{}
		for _, s := range sites {
			tail[s.call] = true
		}
		for _, b := range f.Blocks {
			for _, in := range b.Instrs {
				if call, ok := in.(*ir.Call); ok && call.Func == f && !tail[call] {
					c.Remark(Missed, "not-tail-call", f, call.At, "recursive call is not a tail call",
						"its result is used before returning, or other work follows it", nil)
				}
			}
		}
	}
	if len(sites) == 0 {
		return false
	}
	oldEntry := f.Blocks[0]
	newEntry := &ir.Block{Label: "entry", Term: &ir.Jump{At: ir.At{Span: f.Span}, Target: oldEntry}}
	oldEntry.Label = "tailrec.loop"
	// First replace every use of every parameter, then read the (now
	// rewritten) call arguments, so arguments that mention parameters
	// refer to the current iteration's values.
	var phisOut []ir.Instr
	var newPhis []*ir.Phi
	for _, p := range f.Params {
		phi := &ir.Phi{At: ir.At{Span: f.Span}, Dst: f.NewReg(p.Reg.T)}
		ir.ReplaceAllUses(f, p.Reg, phi.Dst)
		newPhis = append(newPhis, phi)
		phisOut = append(phisOut, phi)
	}
	for i, p := range f.Params {
		phi := newPhis[i]
		phi.Edges = append(phi.Edges, ir.PhiEdge{Pred: newEntry, Val: p.Reg})
		for _, s := range sites {
			phi.Edges = append(phi.Edges, ir.PhiEdge{Pred: s.b, Val: s.call.Args[i]})
		}
	}
	for _, s := range sites {
		s.b.Instrs = s.b.Instrs[:len(s.b.Instrs)-1]
		s.b.Term = &ir.Jump{At: s.call.At, Target: oldEntry}
		if c.RemarksOn() {
			c.Remark(Applied, "tail-call-to-loop", f, s.call.At, "self-recursive tail call turned into a loop", "", nil)
		}
	}
	oldEntry.Instrs = append(phisOut, oldEntry.Instrs...)
	f.Blocks = append([]*ir.Block{newEntry}, f.Blocks...)
	f.Renumber()
	c.Changed(len(sites))
	return true
}

// ipcp propagates constants across calls.
func ipcp(c *Context, m *ir.Module) bool {
	type siteList []*ir.Call
	calls := map[*ir.Func]siteList{}
	for _, f := range m.Funcs {
		for _, b := range f.Blocks {
			for _, in := range b.Instrs {
				if call, ok := in.(*ir.Call); ok {
					calls[call.Func] = append(calls[call.Func], call)
				}
			}
		}
	}
	n := 0
	for _, f := range m.Funcs {
		sites := calls[f]
		if f == m.Entry || len(sites) == 0 {
			continue
		}
		// Constant arguments.
		for i, p := range f.Params {
			var k *ir.Const
			same := true
			for _, call := range sites {
				a, ok := call.Args[i].(*ir.Const)
				if !ok || (k != nil && !sameValue(k, a)) {
					same = false
					break
				}
				k = a
			}
			if !same || k == nil {
				continue
			}
			if ir.ReplaceAllUses(f, p.Reg, k) > 0 {
				n++
				if c.RemarksOn() {
					c.Remark(Applied, "constant-argument", f, ir.At{Span: f.Span},
						"parameter "+p.Name+" is "+ir.ConstString(k)+" at every call site", "", map[string]string{"param": p.Name, "value": ir.ConstString(k)})
				}
			}
		}
	}
	// Constant results: every return returns the same constant.
	for _, f := range m.Funcs {
		if f.Result.Kind == ir.TVoid || f == m.Entry {
			continue
		}
		var k *ir.Const
		same := true
		for _, b := range f.Blocks {
			r, ok := b.Term.(*ir.Ret)
			if !ok {
				continue
			}
			v, ok := r.Val.(*ir.Const)
			if !ok || (k != nil && !sameValue(k, v)) {
				same = false
				break
			}
			k = v
		}
		if !same || k == nil {
			continue
		}
		replaced := 0
		for _, g := range m.Funcs {
			repl := map[*ir.Reg]ir.Value{}
			for _, call := range calls[f] {
				if call.Dst != nil {
					repl[call.Dst] = k
				}
			}
			before := countUses(g, repl)
			ir.Substitute(g, repl)
			replaced += before
		}
		if replaced > 0 {
			n++
			if c.RemarksOn() {
				c.Remark(Applied, "constant-return", f, ir.At{Span: f.Span}, "function always returns "+ir.ConstString(k)+"; call results replaced", "", nil)
			}
		}
	}
	c.Changed(n)
	return n > 0
}

func countUses(f *ir.Func, regs map[*ir.Reg]ir.Value) int {
	n := 0
	count := func(p *ir.Value) {
		if r, ok := (*p).(*ir.Reg); ok {
			if _, ok := regs[r]; ok {
				n++
			}
		}
	}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			ir.Operands(in, count)
		}
		ir.TermOperands(b.Term, count)
	}
	return n
}
