// Package optimize is the NEX IR optimizer: a deterministic pipeline of
// passes that transform verified IR into faster, equivalent IR.
//
// # Design
//
// Each pass is a small, independent transformation with a stable name
// (see Passes). A Pipeline is an ordered list of pass names; the optimization
// level selects one (see PipelineFor and docs/compiler/optimization.md).
// Passes run in a fixed order over functions in module order, so the
// result never depends on map iteration or timing.
//
// After every pass the pass manager can verify the IR (ir.Verify); a pass
// that produces invalid IR is reported as a compiler bug naming the pass.
// It can also record the IR of each changed function before and after each
// pass (Snapshots), and every pass reports what it did and did not do as
// structured Remarks with stable codes, which `nex opt --json` and the MCP
// server expose to tools and AI agents.
//
// # Semantics
//
// Every pass preserves NEX semantics exactly, including traps: integer
// overflow, division by zero, MIN / -1 and out-of-range shifts panic at the
// same source location with the same output before them. A check is never
// removed because it "looks" unnecessary; passes remove a check only from a
// proof (constant operands or value ranges) and record the proof in a
// remark. The reference interpreter (package ir/interp) detects unsound
// proofs at run time, and the test suite compares unoptimized and optimized
// execution of every test program.
package optimize

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

// Options configure an optimization run.
type Options struct {
	// Level is 0..3. Level 0 runs no passes.
	Level int
	// Wrap is true for `--overflow wrap`: checked + - * and negation wrap.
	Wrap bool
	// Pipeline overrides the level's pass list (names from Passes).
	Pipeline []string
	// Disable removes passes by name from the pipeline.
	Disable []string
	// NoVerify skips IR verification after each pass. Verification is on
	// by default; it is linear in the size of the IR.
	NoVerify bool
	// VerifyEnds verifies only the input and the final output, not the IR
	// after each pass: what builds use. Invalid IR still never reaches
	// the backend, but the error does not name the pass that produced it.
	// Per-pass verification is a large share of optimization time on big
	// functions; tests and the inspection commands keep it.
	VerifyEnds bool
	// SkipSummaries leaves Report.Functions empty (builds do not use the
	// per-function summaries, which need a CFG and loop analysis each).
	SkipSummaries bool
	// Snapshots records each changed function's IR before and after each
	// pass in the report.
	Snapshots bool
	// Remarks records remarks (applied and missed optimizations) in the
	// report. Without it only counts are kept.
	Remarks bool
}

// Report describes an optimization run. Its JSON form is part of the
// documented `nex opt --json` output (docs/compiler/optimization.md).
type Report struct {
	Level     int           `json:"level"`
	Overflow  string        `json:"overflow"`
	Pipeline  []string      `json:"pipeline"`
	Passes    []PassRun     `json:"passes"`
	Remarks   []Remark      `json:"remarks"`
	Snapshots []Snapshot    `json:"snapshots,omitempty"`
	Before    ModuleStats   `json:"before"`
	After     ModuleStats   `json:"after"`
	Micros    int64         `json:"duration_us"`
	Functions []FuncSummary `json:"functions"`
}

// PassRun is one execution of a pass over the module.
type PassRun struct {
	Pass      string   `json:"pass"`
	Changed   []string `json:"changed_functions"`
	Changes   int      `json:"changes"`
	Micros    int64    `json:"duration_us"`
	InstrsOut int      `json:"instructions_after"`
}

// Remark kinds.
const (
	Applied  = "applied"  // a transformation was made
	Missed   = "missed"   // a transformation was considered and not made; Reason says why
	Analysis = "analysis" // a fact found by an analysis
)

// Remark is a structured note from a pass. Code is a stable identifier
// (documented in docs/compiler/optimization.md); Message is for humans and
// may change.
type Remark struct {
	Pass     string            `json:"pass"`
	Kind     string            `json:"kind"`
	Code     string            `json:"code"`
	Function string            `json:"function"`
	Line     int               `json:"line,omitempty"`
	Column   int               `json:"column,omitempty"`
	Message  string            `json:"message"`
	Reason   string            `json:"reason,omitempty"`
	Facts    map[string]string `json:"facts,omitempty"`
}

// Snapshot is a function's IR text before and after a pass changed it.
type Snapshot struct {
	Pass     string `json:"pass"`
	Function string `json:"function"`
	Before   string `json:"before"`
	After    string `json:"after"`
}

// ModuleStats counts what a module contains.
type ModuleStats struct {
	Functions    int            `json:"functions"`
	Blocks       int            `json:"blocks"`
	Instructions int            `json:"instructions"`
	Locals       int            `json:"locals"`
	Checks       map[string]int `json:"checks"`
}

// Context is what a pass sees while it runs.
type Context struct {
	Mod   *ir.Module
	Wrap  bool
	Level int

	pass    string
	report  *Report
	remarks bool
	changes int
}

// Remark records a remark at an instruction's position (sp may be zero).
func (c *Context) Remark(kind, code string, f *ir.Func, at ir.At, msg, reason string, facts map[string]string) {
	if !c.remarks {
		return
	}
	r := Remark{Pass: c.pass, Kind: kind, Code: code, Function: f.Name, Message: msg, Reason: reason, Facts: facts}
	if c.Mod.File != nil && (at.Span.Start != 0 || at.Span.End != 0) {
		p := c.Mod.File.Position(at.Span.Start)
		r.Line, r.Column = p.Line, p.Column
	}
	c.report.Remarks = append(c.report.Remarks, r)
}

// RemarksOn reports whether remarks are being recorded, so passes can skip
// building expensive messages.
func (c *Context) RemarksOn() bool { return c.remarks }

// Changed counts n transformations made by the current pass.
func (c *Context) Changed(n int) { c.changes += n }

// Pass is a named transformation. Exactly one of Func and Module is set.
type Pass struct {
	Name        string
	Description string
	// Func transforms one function and reports whether it changed it.
	Func func(c *Context, f *ir.Func) bool
	// Module transforms the whole module (interprocedural passes).
	Module func(c *Context, m *ir.Module) bool
}

var registry = map[string]*Pass{}
var order []string

func register(p *Pass) {
	if _, dup := registry[p.Name]; dup {
		panic("optimize: duplicate pass " + p.Name)
	}
	registry[p.Name] = p
	order = append(order, p.Name)
}

// Passes returns every available pass, in registration order.
func Passes() []*Pass {
	out := make([]*Pass, 0, len(order))
	for _, n := range order {
		out = append(out, registry[n])
	}
	return out
}

// Lookup returns a pass by name.
func Lookup(name string) (*Pass, bool) {
	p, ok := registry[name]
	return p, ok
}

// Optimize runs the pipeline for opts over m, in place.
func Optimize(m *ir.Module, opts Options) (*Report, error) {
	start := time.Now()
	rep := &Report{Level: opts.Level, Overflow: "panic", Passes: []PassRun{}, Remarks: []Remark{}}
	if opts.Wrap {
		rep.Overflow = "wrap"
	}
	pipeline := opts.Pipeline
	if pipeline == nil {
		pipeline = PipelineFor(opts.Level)
	}
	disabled := map[string]bool{}
	for _, d := range opts.Disable {
		if _, ok := registry[d]; !ok {
			return nil, fmt.Errorf("optimize: unknown pass %q", d)
		}
		disabled[d] = true
	}
	rep.Before = Stats(m, opts.Wrap)
	if !opts.NoVerify {
		if errs := ir.Verify(m); len(errs) > 0 {
			return nil, fmt.Errorf("optimize: input IR is invalid: %v", errs)
		}
	}
	c := &Context{Mod: m, Wrap: opts.Wrap, Level: opts.Level, report: rep, remarks: opts.Remarks}
	for _, name := range pipeline {
		p, ok := registry[name]
		if !ok {
			return nil, fmt.Errorf("optimize: unknown pass %q", name)
		}
		if disabled[name] {
			continue
		}
		rep.Pipeline = append(rep.Pipeline, name)
		run := PassRun{Pass: name, Changed: []string{}}
		c.pass = name
		c.changes = 0
		t0 := time.Now()
		if p.Module != nil {
			var before map[*ir.Func]string
			if opts.Snapshots {
				before = map[*ir.Func]string{}
				for _, f := range m.Funcs {
					before[f] = funcText(m, f)
				}
			}
			if p.Module(c, m) {
				for _, f := range m.Funcs {
					if opts.Snapshots {
						after := funcText(m, f)
						if b, ok := before[f]; !ok || b != after {
							rep.Snapshots = append(rep.Snapshots, Snapshot{Pass: name, Function: f.Name, Before: b, After: after})
							run.Changed = append(run.Changed, f.Name)
						}
					}
				}
				if !opts.Snapshots {
					run.Changed = append(run.Changed, "*")
				}
			}
		} else {
			for _, f := range m.Funcs {
				var before string
				if opts.Snapshots {
					before = funcText(m, f)
				}
				if p.Func(c, f) {
					run.Changed = append(run.Changed, f.Name)
					if opts.Snapshots {
						rep.Snapshots = append(rep.Snapshots, Snapshot{Pass: name, Function: f.Name, Before: before, After: funcText(m, f)})
					}
				}
			}
		}
		run.Micros = time.Since(t0).Microseconds()
		run.Changes = c.changes
		if !opts.NoVerify && !opts.VerifyEnds {
			if errs := ir.Verify(m); len(errs) > 0 {
				return nil, fmt.Errorf("optimize: internal error: pass %s produced invalid IR: %v", name, errs)
			}
		}
		run.InstrsOut = countInstrs(m)
		rep.Passes = append(rep.Passes, run)
	}
	if !opts.NoVerify && opts.VerifyEnds {
		if errs := ir.Verify(m); len(errs) > 0 {
			return nil, fmt.Errorf("optimize: internal error: the pipeline produced invalid IR (set NEX_VERIFY_EACH=1 to find the pass): %v", errs)
		}
	}
	rep.After = Stats(m, opts.Wrap)
	if !opts.SkipSummaries {
		rep.Functions = Summaries(m, opts.Wrap)
	}
	rep.Micros = time.Since(start).Microseconds()
	return rep, nil
}

func funcText(m *ir.Module, f *ir.Func) string {
	var b strings.Builder
	ir.WriteFunc(&b, m, f)
	return b.String()
}

func countInstrs(m *ir.Module) int {
	n := 0
	for _, f := range m.Funcs {
		for _, b := range f.Blocks {
			n += len(b.Instrs) + 1
		}
	}
	return n
}

// Stats counts blocks, instructions, locals and remaining run-time checks.
func Stats(m *ir.Module, wrap bool) ModuleStats {
	s := ModuleStats{Functions: len(m.Funcs), Checks: map[string]int{}}
	for _, f := range m.Funcs {
		s.Blocks += len(f.Blocks)
		s.Locals += len(f.Locals)
		for _, b := range f.Blocks {
			s.Instructions += len(b.Instrs) + 1
			for _, in := range b.Instrs {
				for _, k := range checksOf(in, wrap) {
					s.Checks[k]++
				}
			}
		}
	}
	return s
}

// checksOf lists the run-time checks the backend will emit for in.
func checksOf(in ir.Instr, wrap bool) []string {
	var out []string
	switch in := in.(type) {
	case *ir.IndexLoad:
		if k, ok := in.Index.(*ir.Const); !ok || k.Int >= uint64(in.Local.T.Len) {
			out = append(out, "bounds")
		}
	case *ir.IndexStore:
		if k, ok := in.Index.(*ir.Const); !ok || k.Int >= uint64(in.Local.T.Len) {
			out = append(out, "bounds")
		}
	case *ir.Binary:
		if in.X.Type().Kind != ir.TInt {
			return nil
		}
		switch in.Op {
		case ir.OpAdd, ir.OpSub, ir.OpMul:
			if !wrap && !in.Safe.Has(ir.NoOverflow) {
				out = append(out, "overflow")
			}
		case ir.OpDiv, ir.OpRem:
			if !in.Safe.Has(ir.NonZeroDivisor) {
				out = append(out, "division_by_zero")
			}
			if in.X.Type().Signed && !in.Safe.Has(ir.NoDivOverflow) {
				out = append(out, "division_overflow")
			}
		case ir.OpShl, ir.OpShr:
			if !in.Safe.Has(ir.ShiftInRange) {
				out = append(out, "shift")
			}
		}
	case *ir.Unary:
		if in.Op == ir.OpNeg && in.X.Type().Kind == ir.TInt && !wrap && !in.Safe.Has(ir.NoOverflow) {
			out = append(out, "overflow")
		}
	}
	return out
}

// sortedKeys returns map keys in sorted order (for deterministic output).
func sortedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
