package optimize

import (
	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

// rangesPass runs range analysis on f and applies what it proves:
//   - Safety bits on checked arithmetic, division and shifts whose check
//     cannot fail (the backend then emits no check, and nuw/nsw flags);
//   - NoOverflow on wrapping arithmetic that provably does not wrap;
//   - comparisons and branches whose outcome the ranges decide are folded.
//
// Every remaining check gets a "check-kept" remark saying which operand
// ranges prevent the proof.
func rangesPass(c *Context, f *ir.Func) bool {
	ra := newRangeAnalysis(f, c.Wrap)
	if !ra.run() {
		c.Remark(Missed, "ranges-diverged", f, ir.At{Span: f.Span}, "range analysis did not converge; no checks removed", "iteration limit", nil)
		return false
	}
	n := 0
	repl := map[*ir.Reg]ir.Value{}
	for _, b := range ra.g.RPO {
		dead := map[ir.Instr]bool{}
		for _, in := range b.Instrs {
			switch in := in.(type) {
			case *ir.Binary:
				if in.Op.IsCompare() {
					x, okx := ra.at(in.X, b)
					y, oky := ra.at(in.Y, b)
					if okx && oky && !x.empty && !y.empty {
						if v, ok := decideCmp(in.Op, x, y); ok {
							repl[in.Dst] = ir.BoolConst(v)
							dead[in] = true
							n++
							if c.RemarksOn() {
								c.Remark(Applied, "compare-folded", f, in.At, "comparison "+in.Op.String()+" is always "+boolWord(v),
									"", map[string]string{"x": x.String(), "y": y.String()})
							}
						}
					}
					continue
				}
				n += proveBinary(c, ra, f, b, in)
			case *ir.Unary:
				if in.Op != ir.OpNeg || in.X.Type().Kind != ir.TInt || in.Safe.Has(ir.NoOverflow) {
					continue
				}
				x, ok := ra.at(in.X, b)
				if !ok || x.empty {
					continue
				}
				t := in.X.Type()
				if ivNeg(x).within(typeRange(t)) {
					in.Safe |= ir.NoOverflow
					n++
					if c.RemarksOn() && !c.Wrap {
						c.Remark(Applied, "check-removed", f, in.At, "overflow check of neg removed", "",
							map[string]string{"check": "overflow", "x": x.String(), "result": ivNeg(x).String()})
					}
				} else if c.RemarksOn() && !c.Wrap {
					c.Remark(Missed, "check-kept", f, in.At, "overflow check of neg kept",
						"x "+x.String()+" includes the minimum of "+t.String(),
						map[string]string{"check": "overflow", "x": x.String()})
				}
			}
		}
		if len(dead) > 0 {
			deleteInstrs(b, func(in ir.Instr) bool { return dead[in] })
		}
		// Branches decided by ranges at the branch (the condition may be
		// computed in a dominating block where it was not yet decided).
		if br, ok := b.Term.(*ir.Branch); ok && br.Then != br.Else {
			if r, ok := br.Cond.(*ir.Reg); ok {
				if cmp, ok := ra.defs[r].(*ir.Binary); ok && cmp.Op.IsCompare() && !dead[cmp] {
					x, okx := ra.at(cmp.X, b)
					y, oky := ra.at(cmp.Y, b)
					if okx && oky && !x.empty && !y.empty {
						if v, ok := decideCmp(cmp.Op, x, y); ok {
							target := br.Else
							if v {
								target = br.Then
							}
							if c.RemarksOn() {
								c.Remark(Applied, "branch-folded", f, br.At, "branch condition is always "+boolWord(v)+" here",
									"", map[string]string{"x": x.String(), "y": y.String()})
							}
							setJump(b, target)
							n++
						}
					}
				}
			}
		}
	}
	ir.Substitute(f, repl)
	if n > 0 {
		// Folded branches may leave unreachable blocks.
		if removeUnreachable(f) > 0 {
			f.Renumber()
		}
	}
	c.Changed(n)
	return n > 0
}

func boolWord(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// proveBinary sets the Safety bits that operand ranges prove for an
// arithmetic, division or shift instruction, with remarks.
func proveBinary(c *Context, ra *rangeAnalysis, f *ir.Func, b *ir.Block, in *ir.Binary) int {
	t := in.X.Type()
	if t.Kind != ir.TInt {
		return 0
	}
	x, okx := ra.at(in.X, b)
	y, oky := ra.at(in.Y, b)
	if !okx || !oky || x.empty || y.empty {
		return 0
	}
	facts := func(extra ...string) map[string]string {
		if !c.RemarksOn() {
			return nil
		}
		m := map[string]string{"x": x.String(), "y": y.String(), "type": t.String()}
		for i := 0; i+1 < len(extra); i += 2 {
			m[extra[i]] = extra[i+1]
		}
		return m
	}
	full := typeRange(t)
	n := 0
	switch in.Op {
	case ir.OpAdd, ir.OpSub, ir.OpMul, ir.OpAddWrap, ir.OpSubWrap, ir.OpMulWrap:
		if in.Safe.Has(ir.NoOverflow) {
			return 0
		}
		exact, _ := exactResult(in.Op, t, x, y)
		checked := (in.Op == ir.OpAdd || in.Op == ir.OpSub || in.Op == ir.OpMul) && !c.Wrap
		if exact.within(full) {
			in.Safe |= ir.NoOverflow
			n++
			if checked && c.RemarksOn() {
				c.Remark(Applied, "check-removed", f, in.At, "overflow check of "+in.Op.String()+" removed: the result always fits "+t.String(),
					"", facts("check", "overflow", "result", exact.String()))
			}
		} else if checked && c.RemarksOn() {
			c.Remark(Missed, "check-kept", f, in.At, "overflow check of "+in.Op.String()+" kept",
				"with x in "+x.String()+" and y in "+y.String()+" the result "+exact.String()+" can leave "+t.String()+" "+full.String(),
				facts("check", "overflow", "result", exact.String()))
		}
	case ir.OpDiv, ir.OpRem:
		zero := fromI64(0)
		if !in.Safe.Has(ir.NonZeroDivisor) {
			if !y.contains(zero) {
				in.Safe |= ir.NonZeroDivisor
				n++
				if c.RemarksOn() {
					c.Remark(Applied, "check-removed", f, in.At, "division-by-zero check of "+in.Op.String()+" removed: the divisor is never 0",
						"", facts("check", "division_by_zero"))
				}
			} else if c.RemarksOn() {
				c.Remark(Missed, "check-kept", f, in.At, "division-by-zero check of "+in.Op.String()+" kept",
					"the divisor's range "+y.String()+" includes 0", facts("check", "division_by_zero"))
			}
		}
		if t.Signed && !in.Safe.Has(ir.NoDivOverflow) {
			minV := full.lo
			if !x.contains(minV) || !y.contains(fromI64(-1)) {
				in.Safe |= ir.NoDivOverflow
				n++
				if c.RemarksOn() {
					c.Remark(Applied, "check-removed", f, in.At, "MIN / -1 check of "+in.Op.String()+" removed", "",
						facts("check", "division_overflow"))
				}
			} else if c.RemarksOn() {
				c.Remark(Missed, "check-kept", f, in.At, "MIN / -1 check of "+in.Op.String()+" kept",
					"x "+x.String()+" includes "+minV.String()+" and y "+y.String()+" includes -1", facts("check", "division_overflow"))
			}
		}
	case ir.OpShl, ir.OpShr:
		if in.Safe.Has(ir.ShiftInRange) {
			return 0
		}
		if y.within(interval{lo: fromI64(0), hi: fromI64(int64(t.Bits - 1))}) {
			in.Safe |= ir.ShiftInRange
			n++
			if c.RemarksOn() {
				c.Remark(Applied, "check-removed", f, in.At, "shift-amount check of "+in.Op.String()+" removed", "",
					facts("check", "shift"))
			}
		} else if c.RemarksOn() {
			c.Remark(Missed, "check-kept", f, in.At, "shift-amount check of "+in.Op.String()+" kept",
				"the shift amount "+y.String()+" can be outside [0, "+itoa(t.Bits-1)+"]", facts("check", "shift"))
		}
	}
	return n
}
