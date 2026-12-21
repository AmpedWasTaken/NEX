package ir

// Def-use and use-def information.
//
// Operands point directly at their defining register (*Reg), so use-def
// chains are implicit: DefUse.Def maps a register back to the instruction
// and block that define it. Def-use chains (every use of a register) are
// built on demand by NewDefUse. Like the CFG, a DefUse is a snapshot.

// Use is one use of a register: by an instruction (Instr non-nil) or by the
// terminator of Block (Instr nil).
type Use struct {
	Block *Block
	Instr Instr
}

// Def is where a register is defined: an instruction in a block, or a
// function parameter (Instr and Block nil, Param set).
type Def struct {
	Block *Block
	Instr Instr
	Param *Param
}

// DefUse maps registers to their definition and uses.
type DefUse struct {
	Defs map[*Reg]Def
	Uses map[*Reg][]Use
}

// NewDefUse scans a function.
func NewDefUse(f *Func) *DefUse {
	du := &DefUse{Defs: make(map[*Reg]Def), Uses: make(map[*Reg][]Use)}
	for _, p := range f.Params {
		du.Defs[p.Reg] = Def{Param: p}
	}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if d := Dst(in); d != nil {
				du.Defs[d] = Def{Block: b, Instr: in}
			}
			Operands(in, func(v *Value) {
				if r, ok := (*v).(*Reg); ok {
					du.Uses[r] = append(du.Uses[r], Use{Block: b, Instr: in})
				}
			})
		}
		if b.Term != nil {
			TermOperands(b.Term, func(v *Value) {
				if r, ok := (*v).(*Reg); ok {
					du.Uses[r] = append(du.Uses[r], Use{Block: b})
				}
			})
		}
	}
	return du
}

// NumUses returns how many operands refer to r.
func (du *DefUse) NumUses(r *Reg) int { return len(du.Uses[r]) }

// ReplaceAllUses replaces every operand equal to old in f by v. It returns
// the number of operands replaced.
func ReplaceAllUses(f *Func, old *Reg, v Value) int {
	n := 0
	rep := func(p *Value) {
		if r, ok := (*p).(*Reg); ok && r == old {
			*p = v
			n++
		}
	}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			Operands(in, rep)
		}
		if b.Term != nil {
			TermOperands(b.Term, rep)
		}
	}
	return n
}

// Substitute rewrites every register operand of f through m (registers
// not in m are kept), following chains so that a→b, b→c rewrites a to c.
// Passes collect replacements and apply them in one sweep with this
// function, which is linear in the size of the function.
func Substitute(f *Func, m map[*Reg]Value) {
	if len(m) == 0 {
		return
	}
	resolve := func(v Value) Value {
		for i := 0; i < len(m)+1; i++ {
			r, ok := v.(*Reg)
			if !ok {
				return v
			}
			n, ok := m[r]
			if !ok {
				return v
			}
			v = n
		}
		return v
	}
	rep := func(p *Value) { *p = resolve(*p) }
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			Operands(in, rep)
		}
		if b.Term != nil {
			TermOperands(b.Term, rep)
		}
	}
}
