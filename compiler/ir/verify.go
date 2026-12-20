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
//   - every register is defined exactly once and every used register is defined;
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
	defined := map[*Reg]bool{}
	define := func(r *Reg) {
		if r == nil {
			return
		}
		if defined[r] {
			fail("register %s defined more than once", RegString(r))
		}
		defined[r] = true
	}
	for _, p := range f.Params {
		define(p.Reg)
	}
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			switch in := in.(type) {
			case *Load:
				define(in.Dst)
			case *Binary:
				define(in.Dst)
			case *Unary:
				define(in.Dst)
			case *Conv:
				define(in.Dst)
			case *Call:
				define(in.Dst)
			}
		}
	}
	use := func(where string, v Value) {
		if r, ok := v.(*Reg); ok && !defined[r] {
			fail("%s uses undefined register %s", where, RegString(r))
		}
	}
	for _, b := range f.Blocks {
		where := BlockString(b)
		for _, in := range b.Instrs {
			s := where + ": " + InstrString(in)
			switch in := in.(type) {
			case *Load:
				if in.Dst.T != in.Local.T {
					fail("%s: register type %s != local type %s", s, in.Dst.T, in.Local.T)
				}
			case *Store:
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
