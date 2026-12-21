package optimize

import (
	"strconv"
	"strings"

	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

func init() {
	register(&Pass{
		Name: "cse",
		Description: "common subexpression elimination over the dominator tree: an instruction equal to a dominating one " +
			"(same operation and operands) reuses its result; checked operations included, since the dominating one has already passed the same check",
		Func: cse,
	})
}

// exprKey returns a key identifying the value computed by a pure (or
// deterministic-trapping) instruction, or "" if the instruction must not be
// merged (calls, loads, phis with effects on order).
func exprKey(in ir.Instr, ids map[*ir.Reg]int) string {
	var b strings.Builder
	op := func(v ir.Value) {
		switch v := v.(type) {
		case *ir.Reg:
			b.WriteString("r")
			b.WriteString(strconv.Itoa(ids[v]))
		case *ir.Const:
			b.WriteString("c")
			b.WriteString(v.T.String())
			b.WriteByte(':')
			switch v.T.Kind {
			case ir.TFloat:
				b.WriteString(strconv.FormatUint(floatBits(v), 16))
			case ir.TStr:
				b.WriteString(strconv.Quote(v.Str))
			default:
				b.WriteString(strconv.FormatUint(ir.ConstVal(v).I, 16))
			}
		}
		b.WriteByte(',')
	}
	switch in := in.(type) {
	case *ir.Binary:
		x, y := in.X, in.Y
		if isCommutative(in.Op) && rank(x, ids) > rank(y, ids) {
			x, y = y, x
		}
		b.WriteString("b")
		b.WriteString(strconv.Itoa(int(in.Op)))
		b.WriteByte(' ')
		b.WriteString(in.X.Type().String())
		b.WriteByte(' ')
		op(x)
		op(y)
	case *ir.Unary:
		b.WriteString("u")
		b.WriteString(strconv.Itoa(int(in.Op)))
		b.WriteByte(' ')
		b.WriteString(in.X.Type().String())
		b.WriteByte(' ')
		op(in.X)
	case *ir.Conv:
		b.WriteString("v")
		b.WriteString(strconv.Itoa(int(in.Kind)))
		b.WriteByte(' ')
		b.WriteString(in.Dst.T.String())
		b.WriteByte(' ')
		op(in.X)
	default:
		return ""
	}
	return b.String()
}

// rank orders operands for commutative keys: registers by definition
// order, constants last.
func rank(v ir.Value, ids map[*ir.Reg]int) int {
	if r, ok := v.(*ir.Reg); ok {
		return ids[r]
	}
	return 1 << 30
}

// cse walks the dominator tree with a scoped table of available
// expressions. Replacing a later instruction by a dominating equal one is
// valid even for checked arithmetic: execution reaches the later one only
// after the earlier one completed without trapping, and the same operands
// give the same outcome.
func cse(c *Context, f *ir.Func) bool {
	g := ir.NewCFG(f)
	ids := map[*ir.Reg]int{}
	for _, p := range f.Params {
		ids[p.Reg] = len(ids)
	}
	for _, b := range g.RPO {
		for _, in := range b.Instrs {
			if d := ir.Dst(in); d != nil {
				ids[d] = len(ids)
			}
		}
	}
	avail := map[string]ir.Instr{}
	repl := map[*ir.Reg]ir.Value{}
	n := 0
	type frame struct {
		b     *ir.Block
		added []string
		done  bool
	}
	stack := []*frame{{b: f.Blocks[0]}}
	for len(stack) > 0 {
		fr := stack[len(stack)-1]
		if fr.done {
			for _, k := range fr.added {
				delete(avail, k)
			}
			stack = stack[:len(stack)-1]
			continue
		}
		fr.done = true
		b := fr.b
		dead := map[ir.Instr]bool{}
		for _, in := range b.Instrs {
			// Operands may refer to replaced registers; key on the
			// replacement so chains of equal expressions collapse.
			ir.Operands(in, func(p *ir.Value) {
				if r, ok := (*p).(*ir.Reg); ok {
					if v, ok := repl[r]; ok {
						*p = v
					}
				}
			})
			k := exprKey(in, ids)
			if k == "" {
				continue
			}
			if prev, ok := avail[k]; ok {
				repl[ir.Dst(in)] = ir.Dst(prev)
				dead[in] = true
				n++
				if bin, ok := in.(*ir.Binary); ok && c.RemarksOn() && ir.CanTrap(in, c.Wrap) {
					c.Remark(Applied, "check-merged", f, bin.At, "repeated "+bin.Op.String()+" reuses an identical dominating computation and its check", "", nil)
				}
				continue
			}
			avail[k] = in
			fr.added = append(fr.added, k)
		}
		if len(dead) > 0 {
			deleteInstrs(b, func(in ir.Instr) bool { return dead[in] })
		}
		children := g.DomChildren(b)
		for i := len(children) - 1; i >= 0; i-- {
			stack = append(stack, &frame{b: children[i]})
		}
	}
	ir.Substitute(f, repl)
	c.Changed(n)
	return n > 0
}
