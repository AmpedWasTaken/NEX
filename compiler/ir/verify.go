package ir

import (
	"fmt"
)

// Verify checks the structural and type invariants of a module and returns
// every violation found. A module produced by the compiler must verify;
// a failure indicates a compiler bug.
//
// Checked invariants:
//   - every block ends in a terminator, and branch targets belong to the function;
//   - every register is defined exactly once; definitions precede uses in a
//     block and dominate uses in reachable blocks;
//   - operand types match each instruction's rules;
//   - return values match the function's result type;
//   - call arguments match the callee's parameters.
func Verify(m *Module) []error {
	var errs []error
	for _, f := range m.Funcs {
		errs = append(errs, verifyFunc(f)...)
	}
	return errs
}

func verifyFunc(f *Func) []error {
	var errs []error
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("%s: %s", f.Name, fmt.Sprintf(format, args...)))
	}
	if len(f.Blocks) == 0 {
		fail("function has no blocks")
		return errs
	}
	blocks := map[*Block]bool{}
	for _, b := range f.Blocks {
		blocks[b] = true
	}
	type location struct {
		block *Block // nil for parameters
		index int
	}
	defined := map[*Reg]location{}
	ids := map[int]*Reg{}
	define := func(r *Reg, loc location) {
		if r == nil {
			return
		}
		if _, exists := defined[r]; exists {
			fail("register %s defined more than once", RegString(r))
		}
		if prior, exists := ids[r.ID]; exists && prior != r {
			fail("duplicate register id %s", RegString(r))
		}
		ids[r.ID] = r
		defined[r] = loc
	}
	for _, p := range f.Params {
		define(p.Reg, location{})
	}
	for _, b := range f.Blocks {
		for i, in := range b.Instrs {
			loc := location{block: b, index: i}
			switch in := in.(type) {
			case *ArrayMake:
				define(in.Dst, loc)
			case *IndexLoad:
				define(in.Dst, loc)
			case *Load:
				define(in.Dst, loc)
			case *Binary:
				define(in.Dst, loc)
			case *Unary:
				define(in.Dst, loc)
			case *Conv:
				define(in.Dst, loc)
			case *Call:
				define(in.Dst, loc)
			}
		}
	}
	dom := dominators(f, blocks)
	locals := map[*Local]bool{}
	for _, l := range f.Locals {
		locals[l] = true
	}
	var current *Block
	var position int
	use := func(where string, v Value) {
		r, ok := v.(*Reg)
		if !ok {
			return
		}
		loc, exists := defined[r]
		if !exists {
			fail("%s uses undefined register %s", where, RegString(r))
			return
		}
		if loc.block == nil {
			return
		}
		if loc.block == current {
			if loc.index >= position {
				fail("%s uses register %s before its definition", where, RegString(r))
			}
			return
		}
		if ds, reachable := dom[current]; reachable && !ds[loc.block] {
			fail("%s: definition of register %s does not dominate use", where, RegString(r))
		}
	}
	for _, b := range f.Blocks {
		current = b
		where := BlockString(b)
		for i, in := range b.Instrs {
			position = i
			s := where + ": " + InstrString(in)
			switch in := in.(type) {
			case *ArrayMake:
				if in.Dst.T.Kind != TArray || len(in.Elems) != in.Dst.T.Len {
					fail("%s: invalid array construction", s)
				}
				for _, v := range in.Elems {
					use(s, v)
					if v.Type() != in.Dst.T.Element() {
						fail("%s: array element type mismatch", s)
					}
				}
			case *IndexLoad:
				if !locals[in.Local] {
					fail("%s: foreign local", s)
				}
				use(s, in.Index)
				if in.Local.T.Kind != TArray || in.Index.Type() != Int(64, false) || in.Dst.T != in.Local.T.Element() {
					fail("%s: invalid array load", s)
				}
			case *IndexStore:
				if !locals[in.Local] {
					fail("%s: foreign local", s)
				}
				use(s, in.Index)
				use(s, in.Val)
				if in.Local.T.Kind != TArray || in.Index.Type() != Int(64, false) || in.Val.Type() != in.Local.T.Element() {
					fail("%s: invalid array store", s)
				}
			case *Load:
				if !locals[in.Local] {
					fail("%s: foreign local", s)
				}
				if in.Dst.T != in.Local.T {
					fail("%s: register type %s != local type %s", s, in.Dst.T, in.Local.T)
				}
			case *Store:
				if !locals[in.Local] {
					fail("%s: foreign local", s)
				}
				use(s, in.Val)
				if in.Val.Type() != in.Local.T {
					fail("%s: value type %s != local type %s", s, in.Val.Type(), in.Local.T)
				}
			case *Binary:
				use(s, in.X)
				use(s, in.Y)
				if in.X.Type() != in.Y.Type() {
					fail("%s: operand types differ", s)
				}
				want := in.X.Type()
				if in.Op.IsCompare() {
					want = Bool
				}
				if in.Dst.T != want {
					fail("%s: result type %s, want %s", s, in.Dst.T, want)
				}
				if in.Op >= OpNeg || in.X.Type().Kind == TStr && !(in.Op == OpEq || in.Op == OpNe) {
					fail("%s: invalid binary op for %s", s, in.X.Type())
				}
				if (in.Op == OpAddWrap || in.Op == OpSubWrap || in.Op == OpMulWrap) && in.X.Type().Kind != TInt {
					fail("%s: wrapping op on %s", s, in.X.Type())
				}
			case *Unary:
				use(s, in.X)
				if in.Op != OpNeg && in.Op != OpNot {
					fail("%s: invalid unary op", s)
				}
				if in.Dst.T != in.X.Type() {
					fail("%s: result type mismatch", s)
				}
			case *Conv:
				use(s, in.X)
			case *Call:
				for _, a := range in.Args {
					use(s, a)
				}
				if len(in.Args) != len(in.Func.Params) {
					fail("%s: %d arguments, callee has %d parameters", s, len(in.Args), len(in.Func.Params))
				} else {
					for i, a := range in.Args {
						if a.Type() != in.Func.Params[i].Reg.T {
							fail("%s: argument %d has type %s, want %s", s, i, a.Type(), in.Func.Params[i].Reg.T)
						}
					}
				}
				if in.Dst == nil && in.Func.Result.Kind != TVoid {
					fail("%s: missing result register", s)
				}
				if in.Dst != nil && in.Dst.T != in.Func.Result {
					fail("%s: result type %s, want %s", s, in.Dst.T, in.Func.Result)
				}
			case *Print:
				if in.Val != nil {
					use(s, in.Val)
					if in.Val.Type().Kind == TVoid {
						fail("%s: cannot print void", s)
					}
				}
			}
		}
		position = len(b.Instrs)
		switch t := b.Term.(type) {
		case nil:
			fail("%s: missing terminator", where)
		case *Ret:
			if t.Val == nil {
				if f.Result.Kind != TVoid {
					fail("%s: ret without value in function returning %s", where, f.Result)
				}
			} else {
				use(where, t.Val)
				if t.Val.Type() != f.Result {
					fail("%s: ret %s in function returning %s", where, t.Val.Type(), f.Result)
				}
			}
		case *Jump:
			if !blocks[t.Target] {
				fail("%s: jump to foreign block", where)
			}
		case *Branch:
			use(where, t.Cond)
			if t.Cond.Type() != Bool {
				fail("%s: branch condition has type %s", where, t.Cond.Type())
			}
			if !blocks[t.Then] || !blocks[t.Else] {
				fail("%s: branch to foreign block", where)
			}
		case *Panic:
			use(where, t.Msg)
			if t.Msg.Type() != Str {
				fail("%s: panic message has type %s", where, t.Msg.Type())
			}
		}
	}
	return errs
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

// dominators computes dominator sets for entry-reachable blocks by fixed-point
// intersection of reachable predecessor sets. Dead predecessors do not change
// dominance on a reachable path.
func dominators(f *Func, blocks map[*Block]bool) map[*Block]map[*Block]bool {
	entry := f.Blocks[0]
	reachable := map[*Block]bool{entry: true}
	preds := map[*Block][]*Block{}
	queue := []*Block{entry}
	for i := 0; i < len(queue); i++ {
		b := queue[i]
		for _, next := range Successors(b.Term) {
			if !blocks[next] {
				continue
			}
			preds[next] = append(preds[next], b)
			if !reachable[next] {
				reachable[next] = true
				queue = append(queue, next)
			}
		}
	}
	dom := map[*Block]map[*Block]bool{entry: {entry: true}}
	for _, b := range queue[1:] {
		set := map[*Block]bool{}
		for r := range reachable {
			set[r] = true
		}
		dom[b] = set
	}
	for changed := true; changed; {
		changed = false
		for _, b := range queue[1:] {
			next := map[*Block]bool{b: true}
			for d := range dom[b] {
				if d == b {
					continue
				}
				all := true
				for _, p := range preds[b] {
					if !dom[p][d] {
						all = false
						break
					}
				}
				if all {
					next[d] = true
				}
			}
			if len(next) != len(dom[b]) {
				dom[b] = next
				changed = true
			}
		}
	}
	return dom
}
