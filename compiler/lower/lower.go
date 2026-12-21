// Package lower translates a type-checked AST into NEX IR.
//
// Lowering runs only on files that checked without errors: every construct
// it meets has a type in the semantic Info. It does no optimization; local
// variables live in IR local slots, and backends (or later IR passes) are
// responsible for promoting them to registers.
package lower

import (
	"fmt"
	"go/constant"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/ir"
	"github.com/AmpedWasTaken/NEX/compiler/semantic"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
	"github.com/AmpedWasTaken/NEX/compiler/types"
)

type loopTargets struct {
	brk, cont *ir.Block
}

type lowerer struct {
	info   *semantic.Info
	mod    *ir.Module
	funcs  map[*semantic.Symbol]*ir.Func
	fn     *ir.Func
	cur    *ir.Block
	locals map[*semantic.Symbol]*ir.Local
	loops  []loopTargets
}

// Lower builds the IR module for a checked file.
func Lower(file *source.File, f *ast.File, info *semantic.Info) (*ir.Module, error) {
	if !info.Complete {
		return nil, fmt.Errorf("lower: file %s has errors", file.Name)
	}
	l := &lowerer{
		info:  info,
		mod:   &ir.Module{Name: info.Module, File: file},
		funcs: map[*semantic.Symbol]*ir.Func{},
	}
	for _, fn := range info.Funcs {
		irf := &ir.Func{Name: info.Module + "." + fn.Sym.Name, Result: irType(fn.Result), Span: fn.Decl.Sp}
		for _, p := range fn.Params {
			irf.Params = append(irf.Params, &ir.Param{Name: p.Name, Reg: irf.NewReg(irType(p.Type))})
		}
		l.funcs[fn.Sym] = irf
		l.mod.Funcs = append(l.mod.Funcs, irf)
		if fn.Sym.Name == "main" {
			l.mod.Entry = irf
		}
	}
	for _, fn := range info.Funcs {
		l.lowerFunc(fn)
	}
	if errs := ir.Verify(l.mod); len(errs) > 0 {
		return nil, fmt.Errorf("lower: internal error: generated IR is invalid: %v", errs)
	}
	return l.mod, nil
}

func irType(t types.Type) ir.Type {
	if a, ok := t.(*types.Array); ok {
		return ir.Array(irType(a.Elem), a.Len)
	}
	switch {
	case t == types.Bool:
		return ir.Bool
	case t == types.Char:
		return ir.Char
	case t == types.Str:
		return ir.Str
	case t == types.F32:
		return ir.F32
	case t == types.F64:
		return ir.F64
	case types.IsInteger(t):
		return ir.Int(types.Bits(t), types.IsSigned(t))
	}
	return ir.Void // unit and never
}

func (l *lowerer) lowerFunc(fn *semantic.Function) {
	f := l.funcs[fn.Sym]
	l.fn = f
	l.locals = map[*semantic.Symbol]*ir.Local{}
	l.cur = f.NewBlock("entry")
	for i, p := range fn.Params {
		t := irType(p.Type)
		if t.Kind == ir.TVoid {
			continue
		}
		slot := f.NewLocal(p.Name, t)
		l.locals[p] = slot
		l.emit(&ir.Store{At: at(p.Ident.Sp), Local: slot, Val: f.Params[i].Reg})
	}
	v := l.lowerBlock(fn.Decl.Body)
	end := source.Span{Start: fn.Decl.Body.Sp.End - 1, End: fn.Decl.Body.Sp.End}
	if l.cur.Term == nil {
		if f.Result.Kind == ir.TVoid {
			l.cur.Term = &ir.Ret{At: at(end)}
		} else if v != nil {
			l.cur.Term = &ir.Ret{At: at(end), Val: v}
		} else {
			l.cur.Term = &ir.Unreachable{At: at(end)}
		}
	}
	// Blocks created after a diverging statement have no predecessors and
	// may lack a terminator.
	for _, b := range f.Blocks {
		if b.Term == nil {
			b.Term = &ir.Unreachable{At: at(end)}
		}
	}
}

func at(sp source.Span) ir.At { return ir.At{Span: sp} }

// emit appends an instruction to the current block. If the block already
// ended (after return, break or panic), the instruction goes to a fresh
// unreachable block.
func (l *lowerer) emit(in ir.Instr) {
	l.live()
	l.cur.Instrs = append(l.cur.Instrs, in)
}

func (l *lowerer) live() {
	if l.cur.Term != nil {
		l.cur = l.fn.NewBlock("dead")
	}
}

func (l *lowerer) terminate(t ir.Term) {
	l.live()
	l.cur.Term = t
}

func (l *lowerer) jump(sp source.Span, target *ir.Block) {
	if l.cur.Term == nil {
		l.cur.Term = &ir.Jump{At: at(sp), Target: target}
	}
}

func (l *lowerer) typeOf(e ast.Expr) types.Type { return l.info.Types[e] }

// constant converts a compile-time value of type t to an IR constant.
func constOf(v constant.Value, t types.Type) *ir.Const {
	it := irType(t)
	switch it.Kind {
	case ir.TBool:
		if constant.BoolVal(v) {
			return &ir.Const{T: it, Int: 1}
		}
		return &ir.Const{T: it}
	case ir.TInt, ir.TChar:
		bits := semantic.IntValue(v)
		if it.Bits < 64 {
			bits &= (uint64(1) << it.Bits) - 1
		}
		return &ir.Const{T: it, Int: bits}
	case ir.TFloat:
		return &ir.Const{T: it, Float: semantic.FloatValue(v)}
	case ir.TStr:
		return &ir.Const{T: it, Str: constant.StringVal(v)}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Statements

func (l *lowerer) lowerBlock(b *ast.Block) ir.Value {
	for _, s := range b.Stmts {
		l.lowerStmt(s)
	}
	if b.Tail != nil {
		v := l.lowerExpr(b.Tail)
		// In statement context the tail's value is discarded.
		if irType(l.typeOf(b)).Kind == ir.TVoid {
			return nil
		}
		return v
	}
	return nil
}

func (l *lowerer) lowerStmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.LetStmt:
		v := l.lowerExpr(s.Value)
		sym := l.info.Locals[s]
		if sym == nil || s.Name.Name == "_" || v == nil {
			return
		}
		slot := l.fn.NewLocal(sym.Name, irType(sym.Type))
		l.locals[sym] = slot
		l.emit(&ir.Store{At: at(s.Sp), Local: slot, Val: v})
	case *ast.AssignStmt:
		if ix, ok := s.Target.(*ast.IndexExpr); ok {
			l.lowerIndexAssign(s, ix)
			return
		}
		id := s.Target.(*ast.IdentExpr)
		sym := l.info.Uses[id.Name]
		slot := l.locals[sym]
		v := l.lowerExpr(s.Value)
		if slot == nil || v == nil {
			return
		}
		if s.Op != token.Assign {
			cur := l.fn.NewReg(slot.T)
			l.emit(&ir.Load{At: at(id.Sp), Dst: cur, Local: slot})
			v = l.binary(s.OpSpan, token.BinaryOf(s.Op), cur, v, slot.T)
		}
		l.emit(&ir.Store{At: at(s.Sp), Local: slot, Val: v})
	case *ast.ExprStmt:
		l.lowerExpr(s.X)
	}
}

// ---------------------------------------------------------------------------
// Expressions

var binOps = map[token.Kind]ir.Op{
	token.Plus: ir.OpAdd, token.Minus: ir.OpSub, token.Star: ir.OpMul, token.Slash: ir.OpDiv,
	token.PlusPct: ir.OpAddWrap, token.MinusPct: ir.OpSubWrap, token.StarPct: ir.OpMulWrap,
	token.Percent: ir.OpRem, token.Amp: ir.OpAnd, token.Pipe: ir.OpOr, token.Caret: ir.OpXor,
	token.Shl: ir.OpShl, token.Shr: ir.OpShr, token.Eq: ir.OpEq, token.NotEq: ir.OpNe,
	token.Lt: ir.OpLt, token.LtEq: ir.OpLe, token.Gt: ir.OpGt, token.GtEq: ir.OpGe,
}

func (l *lowerer) binary(sp source.Span, op token.Kind, x, y ir.Value, operand ir.Type) ir.Value {
	o := binOps[op]
	rt := operand
	if o.IsCompare() {
		rt = ir.Bool
	}
	dst := l.fn.NewReg(rt)
	l.emit(&ir.Binary{At: at(sp), Dst: dst, Op: o, X: x, Y: y})
	return dst
}

// lowerExpr lowers an expression and returns its value, or nil for
// expressions of type () or !.
func (l *lowerer) lowerExpr(e ast.Expr) ir.Value {
	t := l.typeOf(e)
	if v, ok := l.info.Values[e]; ok {
		if c := constOf(v, t); c != nil {
			return c
		}
	}
	switch e := e.(type) {
	case *ast.IdentExpr:
		sym := l.info.Uses[e.Name]
		slot := l.locals[sym]
		if slot == nil {
			return nil // a unit-typed variable
		}
		dst := l.fn.NewReg(slot.T)
		l.emit(&ir.Load{At: at(e.Sp), Dst: dst, Local: slot})
		return dst
	case *ast.ParenExpr:
		return l.lowerExpr(e.X)
	case *ast.UnitLit:
		return nil
	case *ast.ArrayLit:
		var elems []ir.Value
		for _, x := range e.Elems {
			v := l.lowerExpr(x)
			if v == nil {
				return nil
			}
			elems = append(elems, v)
		}
		dst := l.fn.NewReg(irType(t))
		l.emit(&ir.ArrayMake{At: at(e.Sp), Dst: dst, Elems: elems})
		return dst
	case *ast.IndexExpr:
		return l.lowerIndex(e)
	case *ast.UnaryExpr:
		x := l.lowerExpr(e.X)
		if x == nil {
			return nil
		}
		op := ir.OpNeg
		if e.Op == token.Bang {
			op = ir.OpNot
		}
		dst := l.fn.NewReg(x.Type())
		l.emit(&ir.Unary{At: at(e.Sp), Dst: dst, Op: op, X: x})
		return dst
	case *ast.BinaryExpr:
		if e.Op == token.AndAnd || e.Op == token.OrOr {
			return l.lowerLogical(e)
		}
		x := l.lowerExpr(e.X)
		y := l.lowerExpr(e.Y)
		if x == nil || y == nil {
			return nil // an operand diverges
		}
		return l.binary(e.OpSpan, e.Op, x, y, x.Type())
	case *ast.CastExpr:
		return l.lowerCast(e)
	case *ast.CallExpr:
		return l.lowerCall(e)
	case *ast.Block:
		return l.lowerBlock(e)
	case *ast.IfExpr:
		return l.lowerIf(e)
	case *ast.WhileExpr:
		l.lowerWhile(e)
		return nil
	case *ast.LoopExpr:
		l.lowerLoop(e)
		return nil
	case *ast.ForExpr:
		l.lowerFor(e)
		return nil
	case *ast.ReturnExpr:
		var v ir.Value
		if e.X != nil {
			v = l.lowerExpr(e.X)
			if l.cur.Term != nil {
				return nil // the operand itself diverged
			}
		}
		if l.fn.Result.Kind == ir.TVoid {
			v = nil
		}
		l.terminate(&ir.Ret{At: at(e.Sp), Val: v})
		return nil
	case *ast.BreakExpr:
		l.jump(e.Sp, l.loops[len(l.loops)-1].brk)
		return nil
	case *ast.ContinueExpr:
		l.jump(e.Sp, l.loops[len(l.loops)-1].cont)
		return nil
	}
	panic(fmt.Sprintf("lower: unexpected %T (the checker should have rejected it)", e))
}

func (l *lowerer) lowerLogical(e *ast.BinaryExpr) ir.Value {
	result := l.fn.NewLocal("", ir.Bool)
	x := l.lowerExpr(e.X)
	if x == nil {
		return nil
	}
	l.emit(&ir.Store{At: at(e.Sp), Local: result, Val: x})
	rhs := l.fn.NewBlock("logic.rhs")
	done := l.fn.NewBlock("logic.end")
	if e.Op == token.AndAnd {
		l.terminate(&ir.Branch{At: at(e.OpSpan), Cond: x, Then: rhs, Else: done})
	} else {
		l.terminate(&ir.Branch{At: at(e.OpSpan), Cond: x, Then: done, Else: rhs})
	}
	l.cur = rhs
	if y := l.lowerExpr(e.Y); y != nil {
		l.emit(&ir.Store{At: at(e.Sp), Local: result, Val: y})
	}
	l.jump(e.Sp, done)
	l.cur = done
	dst := l.fn.NewReg(ir.Bool)
	l.emit(&ir.Load{At: at(e.Sp), Dst: dst, Local: result})
	return dst
}

func (l *lowerer) lowerCast(e *ast.CastExpr) ir.Value {
	x := l.lowerExpr(e.X)
	if x == nil {
		return nil
	}
	from, to := l.typeOf(e.X), l.typeOf(e)
	dt := irType(to)
	if types.Identical(from, to) {
		return x
	}
	var kind ir.ConvKind
	switch {
	case from == types.Bool:
		kind = ir.ConvBoolToInt
	case from == types.Char:
		kind = ir.ConvCharToInt
	case to == types.Char:
		kind = ir.ConvU8ToChar
	case types.IsInteger(from) && types.IsInteger(to):
		kind = ir.ConvIntToInt
	case types.IsInteger(from):
		kind = ir.ConvIntToFloat
	case types.IsInteger(to):
		kind = ir.ConvFloatToInt
	default:
		kind = ir.ConvFloatToFloat
	}
	dst := l.fn.NewReg(dt)
	l.emit(&ir.Conv{At: at(e.Sp), Dst: dst, Kind: kind, X: x})
	return dst
}

func (l *lowerer) lowerCall(e *ast.CallExpr) ir.Value {
	id := e.Fun.(*ast.IdentExpr)
	sym := l.info.Uses[id.Name]
	var args []ir.Value
	for _, a := range e.Args {
		v := l.lowerExpr(a)
		if l.cur.Term != nil {
			return nil // an argument diverged
		}
		args = append(args, v)
	}
	if sym.Kind == semantic.SymBuiltin {
		switch sym.Builtin {
		case semantic.BuiltinPrint, semantic.BuiltinPrintln:
			var v ir.Value
			if len(args) == 1 {
				v = args[0]
			}
			l.emit(&ir.Print{At: at(e.Sp), Val: v, Newline: sym.Builtin == semantic.BuiltinPrintln})
		case semantic.BuiltinPanic:
			l.terminate(&ir.Panic{At: at(e.Sp), Msg: args[0]})
		case semantic.BuiltinAssert:
			fail := l.fn.NewBlock("assert.fail")
			ok := l.fn.NewBlock("assert.ok")
			l.terminate(&ir.Branch{At: at(e.Sp), Cond: args[0], Then: ok, Else: fail})
			l.cur = fail
			var msg ir.Value = &ir.Const{T: ir.Str, Str: "assertion failed"}
			if len(args) == 2 {
				msg = args[1]
			}
			l.terminate(&ir.Panic{At: at(e.Sp), Msg: msg})
			l.cur = ok
		}
		return nil
	}
	callee := l.funcs[sym]
	call := &ir.Call{At: at(e.Sp), Func: callee, Args: args}
	if callee.Result.Kind != ir.TVoid {
		call.Dst = l.fn.NewReg(callee.Result)
	}
	l.emit(call)
	if l.typeOf(e) == types.Never {
		l.terminate(&ir.Unreachable{At: at(e.Sp)})
	}
	if call.Dst == nil {
		return nil
	}
	return call.Dst
}

func (l *lowerer) lowerIf(e *ast.IfExpr) ir.Value {
	t := irType(l.typeOf(e))
	var result *ir.Local
	if t.Kind != ir.TVoid {
		result = l.fn.NewLocal("", t)
	}
	cond := l.lowerExpr(e.Cond)
	if cond == nil {
		return nil
	}
	then := l.fn.NewBlock("if.then")
	done := l.fn.NewBlock("if.end")
	els := done
	if e.Else != nil {
		els = l.fn.NewBlock("if.else")
	}
	l.terminate(&ir.Branch{At: at(e.Cond.Span()), Cond: cond, Then: then, Else: els})

	l.cur = then
	if v := l.lowerBlock(e.Then); v != nil && result != nil {
		l.emit(&ir.Store{At: at(e.Then.Sp), Local: result, Val: v})
	}
	l.jump(e.Then.Sp, done)

	if e.Else != nil {
		l.cur = els
		if v := l.lowerExpr(e.Else); v != nil && result != nil {
			l.emit(&ir.Store{At: at(e.Else.Span()), Local: result, Val: v})
		}
		l.jump(e.Else.Span(), done)
	}

	l.cur = done
	if result == nil {
		return nil
	}
	dst := l.fn.NewReg(t)
	l.emit(&ir.Load{At: at(e.Sp), Dst: dst, Local: result})
	return dst
}

func (l *lowerer) lowerWhile(e *ast.WhileExpr) {
	head := l.fn.NewBlock("while.cond")
	body := l.fn.NewBlock("while.body")
	exit := l.fn.NewBlock("while.end")
	l.jump(e.Sp, head)
	l.cur = head
	cond := l.lowerExpr(e.Cond)
	if cond != nil {
		l.terminate(&ir.Branch{At: at(e.Cond.Span()), Cond: cond, Then: body, Else: exit})
	}
	l.cur = body
	l.loops = append(l.loops, loopTargets{brk: exit, cont: head})
	l.lowerBlock(e.Body)
	l.loops = l.loops[:len(l.loops)-1]
	l.jump(e.Body.Sp, head)
	l.cur = exit
}

func (l *lowerer) lowerLoop(e *ast.LoopExpr) {
	body := l.fn.NewBlock("loop.body")
	exit := l.fn.NewBlock("loop.end")
	l.jump(e.Sp, body)
	l.cur = body
	l.loops = append(l.loops, loopTargets{brk: exit, cont: body})
	l.lowerBlock(e.Body)
	l.loops = l.loops[:len(l.loops)-1]
	l.jump(e.Body.Sp, body)
	l.cur = exit
}

// lowerFor lowers `for i in lo..hi` and `for i in lo..=hi`. The bounds are
// evaluated once, before the first iteration. The loop variable is never
// incremented past hi, so iterating up to the maximum value of the type
// does not overflow.
func (l *lowerer) lowerFor(e *ast.ForExpr) {
	r := e.Iter.(*ast.RangeExpr)
	t := irType(l.typeOf(r))
	lo := l.lowerExpr(r.Lo)
	hi := l.lowerExpr(r.Hi)
	if lo == nil || hi == nil {
		return
	}
	name := "_"
	sym := l.info.Locals[e]
	if sym != nil {
		name = sym.Name
	}
	iv := l.fn.NewLocal(name, t)
	if sym != nil {
		l.locals[sym] = iv
	}
	end := l.fn.NewLocal("", t)
	l.emit(&ir.Store{At: at(r.Sp), Local: iv, Val: lo})
	l.emit(&ir.Store{At: at(r.Sp), Local: end, Val: hi})

	check := l.fn.NewBlock("for.check")
	body := l.fn.NewBlock("for.body")
	next := l.fn.NewBlock("for.next")
	exit := l.fn.NewBlock("for.end")

	// Enter the loop only if the range is non-empty.
	op := ir.OpLt
	if r.Inclusive {
		op = ir.OpLe
	}
	l.jump(e.Sp, check)
	l.cur = check
	i := l.fn.NewReg(t)
	l.emit(&ir.Load{At: at(r.Sp), Dst: i, Local: iv})
	h := l.fn.NewReg(t)
	l.emit(&ir.Load{At: at(r.Sp), Dst: h, Local: end})
	c := l.fn.NewReg(ir.Bool)
	l.emit(&ir.Binary{At: at(r.Sp), Dst: c, Op: op, X: i, Y: h})
	l.terminate(&ir.Branch{At: at(r.Sp), Cond: c, Then: body, Else: exit})

	l.cur = body
	l.loops = append(l.loops, loopTargets{brk: exit, cont: next})
	l.lowerBlock(e.Body)
	l.loops = l.loops[:len(l.loops)-1]
	l.jump(e.Body.Sp, next)

	// next: if i == hi (last value) leave; otherwise i += 1 and re-check.
	// Here i < hi (inclusive ranges left above when i == hi), so i + 1
	// cannot overflow and needs no check.
	l.cur = next
	i2 := l.fn.NewReg(t)
	l.emit(&ir.Load{At: at(r.Sp), Dst: i2, Local: iv})
	if r.Inclusive {
		h2 := l.fn.NewReg(t)
		l.emit(&ir.Load{At: at(r.Sp), Dst: h2, Local: end})
		last := l.fn.NewReg(ir.Bool)
		l.emit(&ir.Binary{At: at(r.Sp), Dst: last, Op: ir.OpEq, X: i2, Y: h2})
		inc := l.fn.NewBlock("for.inc")
		l.terminate(&ir.Branch{At: at(r.Sp), Cond: last, Then: exit, Else: inc})
		l.cur = inc
	}
	n := l.fn.NewReg(t)
	l.emit(&ir.Binary{At: at(r.Sp), Dst: n, Op: ir.OpAddWrap, X: i2, Y: &ir.Const{T: t, Int: 1}})
	l.emit(&ir.Store{At: at(r.Sp), Local: iv, Val: n})
	l.jump(e.Sp, check)
	l.cur = exit
}
