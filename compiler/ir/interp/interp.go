// Package interp executes NEX IR directly.
//
// The interpreter exists for testing: it gives every IR program a reference
// meaning that does not depend on LLVM or clang, so an optimization can be
// checked by running a module before and after the transformation and
// comparing output, panics and exit status (differential testing). It
// implements the IR semantics of docs/compiler/ir.md exactly as the LLVM
// backend does: checked integer arithmetic traps, wrapping arithmetic
// wraps, division and shifts are checked, float-to-int conversion
// saturates, and output is formatted like the C runtime.
//
// In addition, the interpreter validates optimizer proofs: when an
// instruction carries a Safety bit (for example NoOverflow) but its check
// would fail on the actual operands, execution stops with a
// SafetyViolation error. Such an error is always a compiler bug.
package interp

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/AmpedWasTaken/NEX/compiler/ir"
)

// Options configure a run.
type Options struct {
	// Wrap selects `--overflow wrap` semantics for + - * and negation.
	Wrap bool
	// MaxSteps bounds the number of executed instructions (0: 100 million).
	MaxSteps int64
	// MaxDepth bounds the call depth (0: 10000).
	MaxDepth int
}

// Result is the observable behavior of a run.
type Result struct {
	Output string
	// Panic is the panic message, or "" if the program returned normally.
	Panic string
	// Line and Column locate the panic in the source.
	Line, Column int
	// Steps is the number of instructions executed.
	Steps int64
}

// Errors that are not program behavior.
var (
	ErrStepLimit  = errors.New("interp: step limit exceeded")
	ErrDepthLimit = errors.New("interp: call depth limit exceeded")
)

// SafetyViolation reports an instruction whose Safety bit claims a check
// cannot fail, executed with operands for which it does.
type SafetyViolation struct {
	Func  string
	Instr string
	Check string
}

func (e *SafetyViolation) Error() string {
	return fmt.Sprintf("interp: unsound optimizer proof in %s: %s fails its %s check", e.Func, e.Instr, e.Check)
}

// value is a concrete IR value (see ir.Val).
type value = ir.Val

type panicked struct {
	msg string
	at  ir.At
}

type machine struct {
	mod   *ir.Module
	opts  Options
	out   strings.Builder
	steps int64
	depth int
}

// Run executes the module's entry function.
func Run(m *ir.Module, opts Options) (*Result, error) {
	if m.Entry == nil {
		return nil, errors.New("interp: module has no entry function")
	}
	if opts.MaxSteps == 0 {
		opts.MaxSteps = 100_000_000
	}
	if opts.MaxDepth == 0 {
		opts.MaxDepth = 10000
	}
	mc := &machine{mod: m, opts: opts}
	_, p, err := mc.call(m.Entry, nil)
	res := &Result{Output: mc.out.String(), Steps: mc.steps}
	if err != nil {
		return res, err
	}
	if p != nil {
		res.Panic = p.msg
		if m.File != nil {
			pos := m.File.Position(p.at.Span.Start)
			res.Line, res.Column = pos.Line, pos.Column
		}
	}
	return res, nil
}

type frame struct {
	regs   map[*ir.Reg]value
	locals map[*ir.Local]value
}

func (mc *machine) call(f *ir.Func, args []value) (value, *panicked, error) {
	mc.depth++
	defer func() { mc.depth-- }()
	if mc.depth > mc.opts.MaxDepth {
		return value{}, nil, ErrDepthLimit
	}
	fr := &frame{regs: make(map[*ir.Reg]value), locals: make(map[*ir.Local]value)}
	for i, p := range f.Params {
		fr.regs[p.Reg] = args[i]
	}
	var prev *ir.Block
	b := f.Blocks[0]
	for {
		// Phis read their operands simultaneously, on entry to the block.
		n := 0
		for n < len(b.Instrs) {
			if _, ok := b.Instrs[n].(*ir.Phi); !ok {
				break
			}
			n++
		}
		if n > 0 {
			vals := make([]value, n)
			for i := 0; i < n; i++ {
				phi := b.Instrs[i].(*ir.Phi)
				found := false
				for _, e := range phi.Edges {
					if e.Pred == prev {
						vals[i] = fr.get(e.Val)
						found = true
						break
					}
				}
				if !found {
					return value{}, nil, fmt.Errorf("interp: %s: phi has no edge for the predecessor", f.Name)
				}
			}
			for i := 0; i < n; i++ {
				fr.regs[b.Instrs[i].(*ir.Phi).Dst] = vals[i]
			}
		}
		for _, in := range b.Instrs[n:] {
			mc.steps++
			if mc.steps > mc.opts.MaxSteps {
				return value{}, nil, ErrStepLimit
			}
			p, err := mc.exec(f, fr, in)
			if err != nil || p != nil {
				return value{}, p, err
			}
		}
		// Terminators count too: an optimized empty loop executes only jumps.
		mc.steps++
		if mc.steps > mc.opts.MaxSteps {
			return value{}, nil, ErrStepLimit
		}
		switch t := b.Term.(type) {
		case *ir.Ret:
			if t.Val == nil {
				return value{}, nil, nil
			}
			return fr.get(t.Val), nil, nil
		case *ir.Jump:
			prev, b = b, t.Target
		case *ir.Branch:
			prev = b
			if fr.get(t.Cond).I != 0 {
				b = t.Then
			} else {
				b = t.Else
			}
		case *ir.Panic:
			return value{}, &panicked{msg: fr.get(t.Msg).S, at: t.At}, nil
		case *ir.Unreachable:
			return value{}, nil, fmt.Errorf("interp: %s: reached unreachable", f.Name)
		default:
			return value{}, nil, fmt.Errorf("interp: %s: block without terminator", f.Name)
		}
	}
}

func (fr *frame) get(v ir.Value) value {
	switch v := v.(type) {
	case *ir.Reg:
		return fr.regs[v]
	case *ir.Const:
		return ir.ConstVal(v)
	}
	return value{}
}

func (mc *machine) violation(f *ir.Func, in ir.Instr, check string) error {
	return &SafetyViolation{Func: f.Name, Instr: ir.InstrString(in), Check: check}
}

func (mc *machine) exec(f *ir.Func, fr *frame, in ir.Instr) (*panicked, error) {
	switch in := in.(type) {
	case *ir.ArrayMake:
		elems := make([]value, len(in.Elems))
		for i, x := range in.Elems {
			elems[i] = fr.get(x)
		}
		fr.regs[in.Dst] = value{Array: &elems}
	case *ir.IndexLoad:
		i := fr.get(in.Index).I
		if i >= uint64(in.Local.T.Len) {
			return &panicked{msg: "index out of bounds", at: in.At}, nil
		}
		a := fr.locals[in.Local].Array
		if a == nil {
			return nil, fmt.Errorf("interp: uninitialized array %s", in.Local.Name)
		}
		fr.regs[in.Dst] = (*a)[i]
	case *ir.IndexStore:
		i := fr.get(in.Index).I
		if i >= uint64(in.Local.T.Len) {
			return &panicked{msg: "index out of bounds", at: in.At}, nil
		}
		a := fr.locals[in.Local].Array
		if a == nil {
			return nil, fmt.Errorf("interp: uninitialized array %s", in.Local.Name)
		}
		elems := append([]value(nil), (*a)...)
		elems[i] = fr.get(in.Val)
		fr.locals[in.Local] = value{Array: &elems}
	case *ir.Load:
		fr.regs[in.Dst] = fr.locals[in.Local] // never-stored slots read as zero
	case *ir.Store:
		fr.locals[in.Local] = fr.get(in.Val)
	case *ir.Binary:
		r, trap := ir.EvalBinary(in.Op, in.X.Type(), fr.get(in.X), fr.get(in.Y), mc.opts.Wrap)
		if err := mc.checkProof(f, in, in.Safe, in.Op, in.X.Type(), fr.get(in.X), fr.get(in.Y)); err != nil {
			return nil, err
		}
		if trap != ir.NoTrap {
			return &panicked{msg: trap.Message(), at: in.At}, nil
		}
		fr.regs[in.Dst] = r
	case *ir.Unary:
		x := fr.get(in.X)
		r, trap := ir.EvalUnary(in.Op, in.X.Type(), x, mc.opts.Wrap)
		if in.Safe.Has(ir.NoOverflow) && in.Op == ir.OpNeg && in.X.Type().Kind == ir.TInt && ir.NegOverflows(in.X.Type(), x.I) {
			return nil, mc.violation(f, in, "overflow")
		}
		if trap != ir.NoTrap {
			return &panicked{msg: trap.Message(), at: in.At}, nil
		}
		fr.regs[in.Dst] = r
	case *ir.Conv:
		fr.regs[in.Dst] = ir.EvalConv(in.Kind, in.X.Type(), in.Dst.T, fr.get(in.X))
	case *ir.Call:
		args := make([]value, len(in.Args))
		for i, a := range in.Args {
			args[i] = fr.get(a)
		}
		r, p, err := mc.call(in.Func, args)
		if err != nil || p != nil {
			return p, err
		}
		if in.Dst != nil {
			fr.regs[in.Dst] = r
		}
	case *ir.Print:
		if in.Val != nil {
			mc.out.WriteString(Format(in.Val.Type(), fr.get(in.Val)))
		}
		if in.Newline {
			mc.out.WriteByte('\n')
		}
	case *ir.Phi:
		return nil, fmt.Errorf("interp: %s: phi after a non-phi instruction", f.Name)
	}
	return nil, nil
}

// checkProof validates the Safety bits of a binary instruction against the
// actual operands: a bit claims that a check cannot fail, so the operation
// must not wrap (NoOverflow, even for wrapping ops or in wrap mode), divide
// by zero, divide MIN by -1 or shift out of range.
func (mc *machine) checkProof(f *ir.Func, in ir.Instr, s ir.Safety, op ir.Op, t ir.Type, x, y value) error {
	if s == 0 || t.Kind != ir.TInt {
		return nil
	}
	if s.Has(ir.NoOverflow) {
		var ovf bool
		switch op {
		case ir.OpAdd, ir.OpAddWrap:
			_, ovf = ir.AddOverflows(t, x.I, y.I)
		case ir.OpSub, ir.OpSubWrap:
			_, ovf = ir.SubOverflows(t, x.I, y.I)
		case ir.OpMul, ir.OpMulWrap:
			_, ovf = ir.MulOverflows(t, x.I, y.I)
		}
		if ovf {
			return mc.violation(f, in, "overflow")
		}
	}
	if s.Has(ir.NonZeroDivisor) && y.I == 0 {
		return mc.violation(f, in, "division-by-zero")
	}
	if s.Has(ir.NoDivOverflow) && t.Signed && x.I == ir.MinInt(t) && y.I == ir.Mask(t.Bits) {
		return mc.violation(f, in, "division-overflow")
	}
	if s.Has(ir.ShiftInRange) && y.I >= uint64(t.Bits) {
		return mc.violation(f, in, "shift")
	}
	return nil
}

// Format renders a value exactly as the C runtime's print functions do.
func Format(t ir.Type, v value) string {
	switch t.Kind {
	case ir.TBool:
		if v.I != 0 {
			return "true"
		}
		return "false"
	case ir.TInt:
		if t.Signed {
			return strconv.FormatInt(ir.SignExtend(v.I, t.Bits), 10)
		}
		return strconv.FormatUint(v.I, 10)
	case ir.TChar:
		return string(rune(v.I))
	case ir.TStr:
		return v.S
	case ir.TFloat:
		return FormatFloat(v.F, t.Bits)
	}
	return ""
}

// FormatFloat formats like the runtime's print_float: the shortest decimal
// that reads back exactly; positional for decimal exponents in [-5, 17)
// without a trailing ".0", otherwise d.ddde[-]x.
func FormatFloat(x float64, bitsz int) string {
	switch {
	case math.IsNaN(x):
		return "NaN"
	case math.IsInf(x, 1):
		return "inf"
	case math.IsInf(x, -1):
		return "-inf"
	case x == 0:
		if math.Signbit(x) {
			return "-0"
		}
		return "0"
	}
	s := strconv.FormatFloat(x, 'e', -1, bitsz) // [-]d[.ddd]e[+-]xx
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	mant, expStr, _ := strings.Cut(s, "e")
	exp, _ := strconv.Atoi(expStr)
	digits := strings.Replace(mant, ".", "", 1)
	digits = strings.TrimRight(digits, "0")
	if digits == "" {
		digits = "0"
	}
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	nd := len(digits)
	if exp >= -5 && exp < 17 {
		switch {
		case exp < 0:
			b.WriteString("0.")
			b.WriteString(strings.Repeat("0", -exp-1))
			b.WriteString(digits)
		case exp+1 >= nd:
			b.WriteString(digits)
			b.WriteString(strings.Repeat("0", exp+1-nd))
		default:
			b.WriteString(digits[:exp+1])
			b.WriteByte('.')
			b.WriteString(digits[exp+1:])
		}
		return b.String()
	}
	b.WriteByte(digits[0])
	if nd > 1 {
		b.WriteByte('.')
		b.WriteString(digits[1:])
	}
	b.WriteByte('e')
	b.WriteString(strconv.Itoa(exp))
	return b.String()
}
