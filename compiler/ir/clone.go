package ir

// CloneFunc returns a deep copy of f's body: new blocks, registers, locals
// and instructions, with the same names, types, spans and Safety bits.
// Calls still refer to the original callees. The copy is a separate
// function that can be transformed independently, for example by the
// inliner (which splices a copy into a caller) or by tests.
func CloneFunc(f *Func) *Func {
	c := &Func{Name: f.Name, Result: f.Result, Span: f.Span, nextReg: f.nextReg}
	regs := map[*Reg]*Reg{}
	reg := func(r *Reg) *Reg {
		if r == nil {
			return nil
		}
		if n, ok := regs[r]; ok {
			return n
		}
		n := &Reg{ID: r.ID, T: r.T}
		regs[r] = n
		return n
	}
	for _, p := range f.Params {
		c.Params = append(c.Params, &Param{Name: p.Name, Reg: reg(p.Reg)})
	}
	locals := map[*Local]*Local{}
	for _, l := range f.Locals {
		n := &Local{ID: l.ID, Name: l.Name, T: l.T}
		locals[l] = n
		c.Locals = append(c.Locals, n)
	}
	blocks := map[*Block]*Block{}
	for _, b := range f.Blocks {
		n := &Block{ID: b.ID, Label: b.Label}
		blocks[b] = n
		c.Blocks = append(c.Blocks, n)
	}
	val := func(v Value) Value {
		switch v := v.(type) {
		case *Reg:
			return reg(v)
		case *Const:
			cc := *v
			return &cc
		}
		return v
	}
	for _, b := range f.Blocks {
		nb := blocks[b]
		for _, in := range b.Instrs {
			nb.Instrs = append(nb.Instrs, cloneInstr(in, reg, val, locals, blocks))
		}
		nb.Term = cloneTerm(b.Term, val, blocks)
	}
	return c
}

func cloneInstr(in Instr, reg func(*Reg) *Reg, val func(Value) Value, locals map[*Local]*Local, blocks map[*Block]*Block) Instr {
	switch in := in.(type) {
	case *Phi:
		n := &Phi{At: in.At, Dst: reg(in.Dst)}
		for _, e := range in.Edges {
			n.Edges = append(n.Edges, PhiEdge{Pred: blocks[e.Pred], Val: val(e.Val)})
		}
		return n
	case *ArrayMake:
		n := &ArrayMake{At: in.At, Dst: reg(in.Dst)}
		for _, x := range in.Elems {
			n.Elems = append(n.Elems, val(x))
		}
		return n
	case *IndexLoad:
		return &IndexLoad{At: in.At, Dst: reg(in.Dst), Local: locals[in.Local], Index: val(in.Index)}
	case *IndexStore:
		return &IndexStore{At: in.At, Local: locals[in.Local], Index: val(in.Index), Val: val(in.Val)}
	case *Load:
		return &Load{At: in.At, Dst: reg(in.Dst), Local: locals[in.Local]}
	case *Store:
		return &Store{At: in.At, Local: locals[in.Local], Val: val(in.Val)}
	case *Binary:
		return &Binary{At: in.At, Dst: reg(in.Dst), Op: in.Op, X: val(in.X), Y: val(in.Y), Safe: in.Safe}
	case *Unary:
		return &Unary{At: in.At, Dst: reg(in.Dst), Op: in.Op, X: val(in.X), Safe: in.Safe}
	case *Conv:
		return &Conv{At: in.At, Dst: reg(in.Dst), Kind: in.Kind, X: val(in.X)}
	case *Call:
		n := &Call{At: in.At, Dst: reg(in.Dst), Func: in.Func}
		for _, a := range in.Args {
			n.Args = append(n.Args, val(a))
		}
		return n
	case *Print:
		n := &Print{At: in.At, Newline: in.Newline}
		if in.Val != nil {
			n.Val = val(in.Val)
		}
		return n
	}
	panic("ir: cloneInstr: unknown instruction")
}

func cloneTerm(t Term, val func(Value) Value, blocks map[*Block]*Block) Term {
	switch t := t.(type) {
	case *Ret:
		n := &Ret{At: t.At}
		if t.Val != nil {
			n.Val = val(t.Val)
		}
		return n
	case *Jump:
		return &Jump{At: t.At, Target: blocks[t.Target]}
	case *Branch:
		return &Branch{At: t.At, Cond: val(t.Cond), Then: blocks[t.Then], Else: blocks[t.Else]}
	case *Panic:
		return &Panic{At: t.At, Msg: val(t.Msg)}
	case *Unreachable:
		return &Unreachable{At: t.At}
	}
	return nil
}

// CloneBody copies src's blocks into dst for inlining: registers are
// allocated in dst (dst.NewReg), locals are appended to dst.Locals, and
// block IDs are left for the caller to renumber. It returns the new blocks
// (entry first) and the registers that stand for src's parameters. The
// blocks are not added to dst.Blocks.
func CloneBody(src, dst *Func) (blocks []*Block, params []*Reg) {
	regs := map[*Reg]*Reg{}
	reg := func(r *Reg) *Reg {
		if r == nil {
			return nil
		}
		if n, ok := regs[r]; ok {
			return n
		}
		n := dst.NewReg(r.T)
		regs[r] = n
		return n
	}
	for _, p := range src.Params {
		params = append(params, reg(p.Reg))
	}
	locals := map[*Local]*Local{}
	for _, l := range src.Locals {
		locals[l] = dst.NewLocal(l.Name, l.T)
	}
	bmap := map[*Block]*Block{}
	for _, b := range src.Blocks {
		n := &Block{ID: -1, Label: b.Label}
		bmap[b] = n
		blocks = append(blocks, n)
	}
	val := func(v Value) Value {
		switch v := v.(type) {
		case *Reg:
			return reg(v)
		case *Const:
			cc := *v
			return &cc
		}
		return v
	}
	for _, b := range src.Blocks {
		nb := bmap[b]
		for _, in := range b.Instrs {
			nb.Instrs = append(nb.Instrs, cloneInstr(in, reg, val, locals, bmap))
		}
		nb.Term = cloneTerm(b.Term, val, bmap)
	}
	return blocks, params
}
