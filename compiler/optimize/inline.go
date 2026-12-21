package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name: "inline",
		Description: "inline calls to small non-recursive functions (bottom-up over the call graph) and delete functions " +
			"that are no longer called; panics in inlined code keep the callee's source location",
		Module: inlinePass,
	})
}

// Inlining thresholds, in IR instructions (phis excluded, terminators
// included). A callee with a single call site may be larger, since
// inlining it does not duplicate code.
func inlineLimits(level int) (normal, single int) {
	if level >= 3 {
		return 120, 600
	}
	return 40, 300
}

// InlineCost is the size measure used by the inliner.
func InlineCost(f *ir.Func) int {
	n := 0
	for _, b := range f.Blocks {
		n++ // terminator
		for _, in := range b.Instrs {
			if _, ok := in.(*ir.Phi); !ok {
				n++
			}
		}
	}
	return n
}

// callGraph describes calls between the module's functions.
type callGraph struct {
	callees   map[*ir.Func][]*ir.Func // with duplicates removed, in order
	sites     map[*ir.Func]int        // number of call instructions targeting f
	recursive map[*ir.Func]bool       // f is on a cycle of calls
}

func newCallGraph(m *ir.Module) *callGraph {
	cg := &callGraph{callees: map[*ir.Func][]*ir.Func{}, sites: map[*ir.Func]int{}, recursive: map[*ir.Func]bool{}}
	for _, f := range m.Funcs {
		seen := map[*ir.Func]bool{}
		for _, b := range f.Blocks {
			for _, in := range b.Instrs {
				if call, ok := in.(*ir.Call); ok {
					cg.sites[call.Func]++
					if !seen[call.Func] {
						seen[call.Func] = true
						cg.callees[f] = append(cg.callees[f], call.Func)
					}
				}
			}
		}
	}
	// Tarjan's strongly connected components.
	index := map[*ir.Func]int{}
	low := map[*ir.Func]int{}
	on := map[*ir.Func]bool{}
	var stack []*ir.Func
	next := 0
	var visit func(f *ir.Func)
	visit = func(f *ir.Func) {
		index[f], low[f] = next, next
		next++
		stack = append(stack, f)
		on[f] = true
		for _, g := range cg.callees[f] {
			if _, ok := index[g]; !ok {
				visit(g)
				low[f] = minInt(low[f], low[g])
			} else if on[g] {
				low[f] = minInt(low[f], index[g])
			}
		}
		if low[f] == index[f] {
			var comp []*ir.Func
			for {
				g := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				on[g] = false
				comp = append(comp, g)
				if g == f {
					break
				}
			}
			if len(comp) > 1 {
				for _, g := range comp {
					cg.recursive[g] = true
				}
			}
		}
	}
	for _, f := range m.Funcs {
		if _, ok := index[f]; !ok {
			visit(f)
		}
	}
	for _, f := range m.Funcs {
		for _, g := range cg.callees[f] {
			if g == f {
				cg.recursive[f] = true
			}
		}
	}
	return cg
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// bottomUp orders functions so that callees come before callers (within a
// recursive cycle, in module order).
func bottomUp(m *ir.Module, cg *callGraph) []*ir.Func {
	var out []*ir.Func
	done := map[*ir.Func]bool{}
	visiting := map[*ir.Func]bool{}
	var visit func(f *ir.Func)
	visit = func(f *ir.Func) {
		if done[f] || visiting[f] {
			return
		}
		visiting[f] = true
		for _, g := range cg.callees[f] {
			visit(g)
		}
		visiting[f] = false
		done[f] = true
		out = append(out, f)
	}
	for _, f := range m.Funcs {
		visit(f)
	}
	return out
}

// NotInlinableReason explains why calls to f are never inlined, or "".
func notInlinableReason(m *ir.Module, cg *callGraph, f *ir.Func, level int) string {
	normal, single := inlineLimits(level)
	switch {
	case f == m.Entry:
		return "it is the program entry point"
	case cg.recursive[f]:
		return "it is recursive"
	}
	cost := InlineCost(f)
	limit := normal
	if cg.sites[f] == 1 {
		limit = single
	}
	if cost > limit {
		return "it is too large: cost " + itoa(cost) + " > limit " + itoa(limit)
	}
	return ""
}

func inlinePass(c *Context, m *ir.Module) bool {
	cg := newCallGraph(m)
	changed := 0
	for _, caller := range bottomUp(m, cg) {
		// Re-scan after each inlined call: the caller's blocks change.
		for {
			b, idx, call := firstInlinableCall(c, m, cg, caller)
			if call == nil {
				break
			}
			if c.RemarksOn() {
				c.Remark(Applied, "inlined", caller, call.At, "inlined call to "+call.Func.Name, "",
					map[string]string{"callee": call.Func.Name, "cost": itoa(InlineCost(call.Func))})
			}
			inlineCall(caller, b, idx, call)
			cg.sites[call.Func]--
			// The copied body's calls are new call sites.
			for _, cb := range call.Func.Blocks {
				for _, in := range cb.Instrs {
					if inner, ok := in.(*ir.Call); ok {
						cg.sites[inner.Func]++
					}
				}
			}
			changed++
		}
	}
	// Report calls that stay.
	if c.RemarksOn() {
		for _, f := range m.Funcs {
			for _, b := range f.Blocks {
				for _, in := range b.Instrs {
					if call, ok := in.(*ir.Call); ok {
						if r := notInlinableReason(m, cg, call.Func, c.Level); r != "" {
							c.Remark(Missed, "not-inlined", f, call.At, "call to "+call.Func.Name+" not inlined", r,
								map[string]string{"callee": call.Func.Name, "cost": itoa(InlineCost(call.Func))})
						}
					}
				}
			}
		}
	}
	// Delete functions that are no longer called.
	removed := removeDeadFuncs(c, m)
	if changed+removed > 0 {
		for _, f := range m.Funcs {
			f.Renumber()
		}
	}
	c.Changed(changed + removed)
	return changed+removed > 0
}

func firstInlinableCall(c *Context, m *ir.Module, cg *callGraph, caller *ir.Func) (*ir.Block, int, *ir.Call) {
	for _, b := range caller.Blocks {
		for i, in := range b.Instrs {
			call, ok := in.(*ir.Call)
			if !ok || call.Func == caller {
				continue
			}
			if notInlinableReason(m, cg, call.Func, c.Level) == "" {
				return b, i, call
			}
		}
	}
	return nil, 0, nil
}

// inlineCall replaces the call at b.Instrs[idx] by a copy of the callee.
func inlineCall(caller *ir.Func, b *ir.Block, idx int, call *ir.Call) {
	callee := call.Func
	blocks, params := ir.CloneBody(callee, caller)

	// Split b after the call: cont gets the rest of b and its terminator.
	cont := &ir.Block{ID: -1, Label: "inline.cont"}
	cont.Instrs = append(cont.Instrs, b.Instrs[idx+1:]...)
	cont.Term = b.Term
	for _, s := range uniqueSuccs(cont) {
		renamePhiPred(s, b, cont)
	}
	b.Instrs = b.Instrs[:idx]
	b.Term = &ir.Jump{At: call.At, Target: blocks[0]}

	// Parameters become the arguments.
	repl := map[*ir.Reg]ir.Value{}
	for i, p := range params {
		repl[p] = call.Args[i]
	}
	// Returns jump to cont; the call's value is a phi of the returned values.
	var rets []ir.PhiEdge
	for _, nb := range blocks {
		if r, ok := nb.Term.(*ir.Ret); ok {
			if r.Val != nil {
				rets = append(rets, ir.PhiEdge{Pred: nb, Val: r.Val})
			}
			nb.Term = &ir.Jump{At: r.At, Target: cont}
		}
	}
	if call.Dst != nil {
		switch len(rets) {
		case 0:
			// The callee never returns (every path panics or loops); the
			// result is never used at run time.
			repl[call.Dst] = zeroConst(call.Dst.T)
		case 1:
			repl[call.Dst] = rets[0].Val
		default:
			phi := &ir.Phi{At: call.At, Dst: caller.NewReg(call.Dst.T), Edges: rets}
			cont.Instrs = append([]ir.Instr{phi}, cont.Instrs...)
			repl[call.Dst] = phi.Dst
		}
	}
	// Insert the callee's blocks and cont right after b.
	pos := 0
	for i, x := range caller.Blocks {
		if x == b {
			pos = i + 1
			break
		}
	}
	nbs := make([]*ir.Block, 0, len(caller.Blocks)+len(blocks)+1)
	nbs = append(nbs, caller.Blocks[:pos]...)
	nbs = append(nbs, blocks...)
	nbs = append(nbs, cont)
	nbs = append(nbs, caller.Blocks[pos:]...)
	caller.Blocks = nbs
	caller.Renumber()
	ir.Substitute(caller, repl)
}

// removeDeadFuncs deletes functions that no call refers to (except the
// entry point).
func removeDeadFuncs(c *Context, m *ir.Module) int {
	if m.Entry == nil {
		return 0 // a library: every function may be used
	}
	used := map[*ir.Func]bool{m.Entry: true}
	work := []*ir.Func{m.Entry}
	for len(work) > 0 {
		f := work[len(work)-1]
		work = work[:len(work)-1]
		for _, b := range f.Blocks {
			for _, in := range b.Instrs {
				if call, ok := in.(*ir.Call); ok && !used[call.Func] {
					used[call.Func] = true
					work = append(work, call.Func)
				}
			}
		}
	}
	keep := m.Funcs[:0]
	n := 0
	for _, f := range m.Funcs {
		if used[f] {
			keep = append(keep, f)
			continue
		}
		n++
		if c.RemarksOn() {
			c.Remark(Applied, "function-removed", f, ir.At{Span: f.Span}, "function is no longer called and was removed", "", nil)
		}
	}
	m.Funcs = keep
	return n
}
