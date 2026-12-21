package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

// FuncSummary describes a function after optimization, for tools and AI
// agents asking where time goes: its size, the run-time checks it still
// contains, its loops and what they contain, and whether calls to it can be
// inlined. The JSON shape is documented in docs/compiler/optimization.md.
type FuncSummary struct {
	Name         string         `json:"name"`
	Line         int            `json:"line"`
	Blocks       int            `json:"blocks"`
	Instructions int            `json:"instructions"`
	InlineCost   int            `json:"inline_cost"`
	Inlinable    bool           `json:"inlinable"`
	NotInlinable string         `json:"not_inlinable_reason,omitempty"`
	Recursive    bool           `json:"recursive"`
	Calls        []string       `json:"calls"`
	Checks       map[string]int `json:"checks"`
	Loops        []LoopSummary  `json:"loops"`
}

// LoopSummary describes one natural loop.
type LoopSummary struct {
	Line         int            `json:"line"`
	Depth        int            `json:"depth"`
	Blocks       int            `json:"blocks"`
	Instructions int            `json:"instructions"`
	Induction    []IVSummary    `json:"induction_variables"`
	Checks       map[string]int `json:"checks"`
	Calls        []string       `json:"calls"`
	Exits        int            `json:"exits"`
}

// IVSummary describes a basic induction variable.
type IVSummary struct {
	Register string `json:"register"`
	Init     string `json:"init"`
	Step     int64  `json:"step"`
	Update   string `json:"update"`
}

// Summaries describes every function of m.
func Summaries(m *ir.Module, wrap bool) []FuncSummary {
	cg := newCallGraph(m)
	out := []FuncSummary{}
	for _, f := range m.Funcs {
		s := FuncSummary{Name: f.Name, Blocks: len(f.Blocks), Checks: map[string]int{}, Calls: []string{}, Loops: []LoopSummary{},
			InlineCost: InlineCost(f), Recursive: cg.recursive[f]}
		if m.File != nil {
			s.Line = m.File.Position(f.Span.Start).Line
		}
		s.NotInlinable = notInlinableReason(m, cg, f, 2)
		s.Inlinable = s.NotInlinable == ""
		for _, g := range cg.callees[f] {
			s.Calls = append(s.Calls, g.Name)
		}
		for _, b := range f.Blocks {
			s.Instructions += len(b.Instrs) + 1
			for _, in := range b.Instrs {
				for _, k := range checksOf(in, wrap) {
					s.Checks[k]++
				}
			}
		}
		g := ir.NewCFG(f)
		for _, l := range g.Loops() {
			ls := LoopSummary{Depth: l.Depth, Blocks: len(l.Blocks), Checks: map[string]int{}, Calls: []string{},
				Induction: []IVSummary{}, Exits: len(l.Exits)}
			if m.File != nil {
				sp := l.Header.Term.Pos()
				if len(l.Header.Instrs) > 0 {
					sp = l.Header.Instrs[len(l.Header.Instrs)-1].Pos()
				}
				ls.Line = m.File.Position(sp.Start).Line
			}
			seen := map[string]bool{}
			for _, b := range g.RPO {
				if !l.Contains(b) {
					continue
				}
				ls.Instructions += len(b.Instrs) + 1
				for _, in := range b.Instrs {
					for _, k := range checksOf(in, wrap) {
						ls.Checks[k]++
					}
					if call, ok := in.(*ir.Call); ok && !seen[call.Func.Name] {
						seen[call.Func.Name] = true
						ls.Calls = append(ls.Calls, call.Func.Name)
					}
				}
			}
			for _, iv := range InductionVars(g, l) {
				ls.Induction = append(ls.Induction, IVSummary{Register: ir.RegString(iv.Reg), Init: ir.ValueString(iv.Init), Step: iv.Step, Update: iv.Op})
			}
			s.Loops = append(s.Loops, ls)
		}
		out = append(out, s)
	}
	return out
}
