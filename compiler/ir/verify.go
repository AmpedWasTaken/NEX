package ir

import (
	"fmt"
)

// Verify checks the structural, type and SSA invariants of a module and
// returns every violation found. A module produced by the compiler, before
// or after any optimization pass, must verify; a failure is a compiler bug.
// The optimizer runs Verify after every pass when verification is on, and
// the LLVM backend refuses unverified IR.
//
// Checked invariants:
//   - the function has blocks; every block appears once, has a unique ID
//     and ends in exactly one terminator; branch targets belong to the
//     function; the entry block has no predecessors;
//   - phis appear only at the start of a block and have exactly one edge
//     per predecessor, with values of the phi's type;
//   - every register is defined exactly once, every used register is
//     defined in the same function, and (in reachable code) its definition
//     dominates every use; a phi's operand must dominate the end of the
//     corresponding predecessor;
//   - operand types match each instruction's rules, conversions match their
//     kind, and Safety bits appear only on instructions they apply to;
//   - loads and stores use the function's own locals, calls target functions
//     of the module with matching arguments, and return values match the
//     function's result type.
//
// Messages are formatted only for violations, so verifying correct IR does
// not allocate per instruction.
func Verify(m *Module) []error {
	funcs := make(map[*Func]bool, len(m.Funcs))
	for _, f := range m.Funcs {
		funcs[f] = true
	}
	var errs []error
	for _, f := range m.Funcs {
		errs = append(errs, verifyFunc(f, funcs)...)
	}
	return errs
}

// VerifyFunc checks one function; calls are checked against the callee's
// signature but not module membership.
func VerifyFunc(f *Func) []error { return verifyFunc(f, nil) }

type verifier struct {
	f    *Func
	errs []error
}

func (v *verifier) fail(format string, args ...any) {
	v.errs = append(v.errs, fmt.Errorf("%s: %s", v.f.Name, fmt.Sprintf(format, args...)))
}

// at describes an instruction for a message (only called on failure).
func at(b *Block, in Instr) string { return BlockString(b) + ": " + InstrString(in) }

type defSite struct {
	block *Block // nil for parameters
	index int    // instruction index within block
}

func verifyFunc(f *Func, funcs map[*Func]bool) []error {
	v := &verifier{f: f}
	if len(f.Blocks) == 0 {
		v.fail("function has no blocks")
		return v.errs
	}

	// Blocks: unique, non-nil, terminated, unique IDs.
	blocks := make(map[*Block]bool, len(f.Blocks))
	ids := make(map[int]bool, len(f.Blocks))
	for i, b := range f.Blocks {
		if b == nil {
			v.fail("block %d is nil", i)
			return v.errs
		}
		if blocks[b] {
			v.fail("%s appears more than once in the block list", BlockString(b))
		}
		blocks[b] = true
		if ids[b.ID] {
			v.fail("block ID %d is used more than once", b.ID)
		}
		ids[b.ID] = true
		if b.Term == nil {
			v.fail("%s: missing terminator", BlockString(b))
		}
		for j, in := range b.Instrs {
			if in == nil {
				v.fail("%s: instruction %d is nil", BlockString(b), j)
				return v.errs
			}
		}
	}
	for _, b := range f.Blocks {
		for _, s := range Successors(b.Term) {
			if s == nil || !blocks[s] {
				v.fail("%s: branch to a block outside the function", BlockString(b))
				return v.errs // the CFG cannot be built
			}
		}
	}
	locals := make(map[*Local]bool, len(f.Locals))
	for _, l := range f.Locals {
		locals[l] = true
	}

	g := NewCFG(f)
	if len(g.Preds[f.Blocks[0]]) > 0 {
		v.fail("entry block %s has predecessors", BlockString(f.Blocks[0]))
	}

	// Definitions.
	defs := make(map[*Reg]defSite)
	regIDs := map[int]*Reg{}
	define := func(r *Reg, site defSite, what func() string) {
		if r == nil {
			return
		}
		if _, dup := defs[r]; dup {
			v.fail("register %s defined more than once (%s)", RegString(r), what())
			return
		}
		if prior, ok := regIDs[r.ID]; ok && prior != r {
			v.fail("duplicate register id %s", RegString(r))
		}
		regIDs[r.ID] = r
		defs[r] = site
	}
	for _, p := range f.Params {
		if p.Reg == nil {
			v.fail("parameter %s has no register", p.Name)
			continue
		}
		define(p.Reg, defSite{}, func() string { return "parameter " + p.Name })
	}
	for _, b := range f.Blocks {
		for i, in := range b.Instrs {
			b, i, in := b, i, in
			define(Dst(in), defSite{b, i}, func() string { return at(b, in) })
		}
	}

	// dominatesUse reports whether register r is available at instruction
	// index idx of block b (idx == len(Instrs) means the terminator).
	available := func(r *Reg, b *Block, idx int) bool {
		d, ok := defs[r]
		if !ok {
			return false
		}
		if d.block == b {
			return d.index < idx
		}
		if d.block == nil || !g.Reachable(b) {
			return true // parameters; unreachable paths are exempt from inter-block dominance
		}
		return g.Dominates(d.block, b)
	}
	use := func(b *Block, idx int, val Value, what func() string) {
		r, ok := val.(*Reg)
		if !ok {
			if val == nil {
				v.fail("%s: nil operand", what())
			}
			return
		}
		if _, ok := defs[r]; !ok {
			v.fail("%s: uses undefined register %s", what(), RegString(r))
			return
		}
		if !available(r, b, idx) {
			if defs[r].block == b && defs[r].index >= idx {
				v.fail("%s: uses register %s before its definition", what(), RegString(r))
			} else {
				v.fail("%s: definition of %s does not dominate use", what(), RegString(r))
			}
		}
	}

	for _, b := range f.Blocks {
		preds := g.Preds[b]
		inPhis := true
		for idx, in := range b.Instrs {
			b, idx, in := b, idx, in
			what := func() string { return at(b, in) }
			if phi, ok := in.(*Phi); ok {
				if !inPhis {
					v.fail("%s: phi after a non-phi instruction", what())
				}
				v.checkPhi(g, b, phi, preds, available, what)
				continue
			}
			inPhis = false
			Operands(in, func(p *Value) { use(b, idx, *p, what) })
			v.checkInstr(in, locals, funcs, what)
		}
		end := len(b.Instrs)
		whatT := func() string { return BlockString(b) + ": " + TermString(b.Term) }
		if b.Term != nil {
			TermOperands(b.Term, func(p *Value) { use(b, end, *p, whatT) })
		}
		switch t := b.Term.(type) {
		case *Ret:
			if t.Val == nil {
				if f.Result.Kind != TVoid {
					v.fail("%s: ret without value in function returning %s", whatT(), f.Result)
				}
			} else if t.Val.Type() != f.Result {
				v.fail("%s: ret %s in function returning %s", whatT(), t.Val.Type(), f.Result)
			}
		case *Branch:
			if t.Cond != nil && t.Cond.Type() != Bool {
				v.fail("%s: branch condition has type %s", whatT(), t.Cond.Type())
			}
		case *Panic:
			if t.Msg != nil && t.Msg.Type() != Str {
				v.fail("%s: panic message has type %s", whatT(), t.Msg.Type())
			}
		}
	}
	return v.errs
}

func (v *verifier) checkPhi(g *CFG, b *Block, phi *Phi, preds []*Block, available func(*Reg, *Block, int) bool, what func() string) {
	if phi.Dst == nil {
		v.fail("%s: phi without a result register", what())
		return
	}
	if phi.Dst.T.Kind == TVoid {
		v.fail("%s: phi of type void", what())
	}
	if b == v.f.Blocks[0] {
		v.fail("%s: phi in the entry block", what())
	}
	seen := make(map[*Block]bool, len(phi.Edges))
	isPred := make(map[*Block]bool, len(preds))
	for _, p := range preds {
		isPred[p] = true
	}
	for _, e := range phi.Edges {
		if seen[e.Pred] {
			v.fail("%s: two edges for predecessor %s", what(), blockName(e.Pred))
		}
		seen[e.Pred] = true
		if !isPred[e.Pred] {
			v.fail("%s: edge from %s, which is not a predecessor", what(), blockName(e.Pred))
			continue
		}
		if e.Val == nil {
			v.fail("%s: nil incoming value", what())
			continue
		}
		if e.Val.Type() != phi.Dst.T {
			v.fail("%s: incoming value from %s has type %s, want %s", what(), blockName(e.Pred), e.Val.Type(), phi.Dst.T)
		}
		if r, ok := e.Val.(*Reg); ok {
			// The value must be available at the end of the predecessor.
			if !available(r, e.Pred, len(e.Pred.Instrs)) {
				if !g.Reachable(e.Pred) {
					continue
				}
				v.fail("%s: incoming value %s does not dominate the end of %s", what(), RegString(r), blockName(e.Pred))
			}
		}
	}
	for _, p := range preds {
		if !seen[p] {
			v.fail("%s: no edge for predecessor %s", what(), blockName(p))
		}
	}
}

func blockName(b *Block) string {
	if b == nil {
		return "<nil>"
	}
	return BlockString(b)
}

func isWrapOp(o Op) bool { return o == OpAddWrap || o == OpSubWrap || o == OpMulWrap }

func (v *verifier) checkInstr(in Instr, locals map[*Local]bool, funcs map[*Func]bool, what func() string) {
	switch in := in.(type) {
	case *ArrayMake:
		if in.Dst == nil || in.Dst.T.Kind != TArray || len(in.Elems) != in.Dst.T.Len {
			v.fail("invalid array construction")
			return
		}
		for _, x := range in.Elems {
			if x == nil || x.Type() != in.Dst.T.Element() {
				v.fail("array element type mismatch")
			}
		}
	case *IndexLoad:
		if in.Local == nil || !locals[in.Local] || in.Dst == nil || in.Index == nil ||
			in.Local.T.Kind != TArray || in.Index.Type() != Int(64, false) || in.Dst.T != in.Local.T.Element() {
			v.fail("invalid array load")
		}
	case *IndexStore:
		if in.Local == nil || !locals[in.Local] || in.Index == nil || in.Val == nil ||
			in.Local.T.Kind != TArray || in.Index.Type() != Int(64, false) || in.Val.Type() != in.Local.T.Element() {
			v.fail("invalid array store")
		}
	case *Load:
		if in.Dst == nil || in.Local == nil {
			v.fail("%s: incomplete load", what())
			return
		}
		if !locals[in.Local] {
			v.fail("%s: local does not belong to the function", what())
		}
		if in.Dst.T != in.Local.T {
			v.fail("%s: register type %s != local type %s", what(), in.Dst.T, in.Local.T)
		}
	case *Store:
		if in.Local == nil || in.Val == nil {
			v.fail("%s: incomplete store", what())
			return
		}
		if !locals[in.Local] {
			v.fail("%s: local does not belong to the function", what())
		}
		if in.Val.Type() != in.Local.T {
			v.fail("%s: value type %s != local type %s", what(), in.Val.Type(), in.Local.T)
		}
	case *Binary:
		if in.Dst == nil || in.X == nil || in.Y == nil {
			v.fail("%s: incomplete instruction", what())
			return
		}
		t := in.X.Type()
		if t != in.Y.Type() {
			v.fail("%s: operand types differ", what())
		}
		want := t
		if in.Op.IsCompare() {
			want = Bool
		}
		if in.Dst.T != want {
			v.fail("%s: result type %s, want %s", what(), in.Dst.T, want)
		}
		ok := true
		switch {
		case in.Op >= OpNeg:
			ok = false
		case in.Op.IsCompare():
			ok = t.Kind != TVoid && t.Kind != TArray && (t.Kind != TStr || in.Op == OpEq || in.Op == OpNe)
		case in.Op == OpAnd || in.Op == OpOr || in.Op == OpXor:
			ok = t.Kind == TInt || t.Kind == TBool
		case isWrapOp(in.Op) || in.Op == OpShl || in.Op == OpShr:
			ok = t.Kind == TInt
		default: // add sub mul div rem
			ok = t.Kind == TInt || t.Kind == TFloat
		}
		if !ok {
			v.fail("%s: invalid binary op for %s", what(), t)
		}
		v.checkSafe(in.Safe, in.Op, t, what)
	case *Unary:
		if in.Dst == nil || in.X == nil {
			v.fail("%s: incomplete instruction", what())
			return
		}
		t := in.X.Type()
		switch in.Op {
		case OpNeg:
			if t.Kind != TInt && t.Kind != TFloat {
				v.fail("%s: neg of %s", what(), t)
			}
		case OpNot:
			if t.Kind != TInt && t.Kind != TBool {
				v.fail("%s: not of %s", what(), t)
			}
		default:
			v.fail("%s: invalid unary op", what())
		}
		if in.Dst.T != t {
			v.fail("%s: result type mismatch", what())
		}
		v.checkSafe(in.Safe, in.Op, t, what)
	case *Conv:
		if in.Dst == nil || in.X == nil {
			v.fail("%s: incomplete conversion", what())
			return
		}
		from, to := in.X.Type().Kind, in.Dst.T.Kind
		var ok bool
		switch in.Kind {
		case ConvIntToInt:
			ok = from == TInt && to == TInt
		case ConvIntToFloat:
			ok = from == TInt && to == TFloat
		case ConvFloatToInt:
			ok = from == TFloat && to == TInt
		case ConvFloatToFloat:
			ok = from == TFloat && to == TFloat
		case ConvBoolToInt:
			ok = from == TBool && to == TInt
		case ConvCharToInt:
			ok = from == TChar && to == TInt
		case ConvU8ToChar:
			ok = from == TInt && to == TChar
		}
		if !ok {
			v.fail("%s: %s cannot convert %s to %s", what(), in.Kind, in.X.Type(), in.Dst.T)
		}
	case *Call:
		if in.Func == nil {
			v.fail("%s: call without a callee", what())
			return
		}
		if funcs != nil && !funcs[in.Func] {
			v.fail("%s: callee is not in the module", what())
		}
		if len(in.Args) != len(in.Func.Params) {
			v.fail("%s: %d arguments, callee has %d parameters", what(), len(in.Args), len(in.Func.Params))
		} else {
			for i, a := range in.Args {
				if a != nil && a.Type() != in.Func.Params[i].Reg.T {
					v.fail("%s: argument %d has type %s, want %s", what(), i, a.Type(), in.Func.Params[i].Reg.T)
				}
			}
		}
		if in.Dst == nil && in.Func.Result.Kind != TVoid {
			v.fail("%s: missing result register", what())
		}
		if in.Dst != nil && in.Dst.T != in.Func.Result {
			v.fail("%s: result type %s, want %s", what(), in.Dst.T, in.Func.Result)
		}
	case *Print:
		if in.Val != nil && in.Val.Type().Kind == TVoid {
			v.fail("%s: cannot print void", what())
		}
	}
}

// checkSafe rejects Safety bits on instructions they do not apply to.
func (v *verifier) checkSafe(s Safety, op Op, t Type, what func() string) {
	if s == 0 {
		return
	}
	allowed := Safety(0)
	if t.Kind == TInt {
		switch op {
		case OpAdd, OpSub, OpMul, OpAddWrap, OpSubWrap, OpMulWrap, OpNeg:
			allowed = NoOverflow
		case OpDiv, OpRem:
			allowed = NonZeroDivisor
			if t.Signed {
				allowed |= NoDivOverflow
			}
		case OpShl, OpShr:
			allowed = ShiftInRange
		}
	}
	if s&^allowed != 0 {
		v.fail("%s: safety bits %q do not apply to %s on %s", what(), (s &^ allowed).String(), op, t)
	}
}

// Successors returns the blocks a terminator can transfer control to.
func Successors(t Term) []*Block {
	switch t := t.(type) {
	case *Jump:
		return []*Block{t.Target}
	case *Branch:
		return []*Block{t.Then, t.Else}
	}
	return nil
}
