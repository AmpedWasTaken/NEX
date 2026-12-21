// Package llvm translates NEX IR into textual LLVM IR (.ll).
//
// The backend generates text rather than linking LLVM libraries, so the NEX
// compiler builds with the Go toolchain alone; `clang` (package toolchain)
// then compiles the text to native code. The emitted IR uses opaque
// pointers and needs LLVM 15 or newer.
//
// NEX semantics that LLVM does not provide directly are implemented here:
// integer overflow, division by zero and out-of-range shifts branch to a
// call to the runtime's nex_panic, and float-to-int casts saturate through
// the llvm.fpto[su]i.sat intrinsics.
package llvm

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/AmpedWasTaken/NEX/compiler/ir"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// Options configure code generation.
type Options struct {
	// Triple is the LLVM target triple. Empty means the default target of
	// the clang that compiles the output.
	Triple string
	// WrapOverflow makes `+`, `-`, `*` and negation on integers wrap
	// (two's complement) instead of panicking on overflow, as with
	// `nex build --overflow wrap`. Division and shift checks are kept.
	WrapOverflow bool
}

// EntrySymbol is the C symbol of the generated entry wrapper that the
// runtime's main() calls.
const EntrySymbol = "nex_user_main"

type emitter struct {
	mod     *ir.Module
	opts    Options
	out     strings.Builder
	strs    map[string]int // string constant -> global index
	strList []string
	decls   map[string]string // intrinsic name -> declaration
	fileStr string

	// per function
	fn       *ir.Func
	body     strings.Builder
	tmp      int
	aliasOf  map[*ir.Reg]ir.Value // no-op conversions: register -> source value
	panics   []string             // out-of-line panic blocks
	cur      string               // label of the LLVM block being emitted
	endLabel map[*ir.Block]string // label of the LLVM block that ends each IR block
	phis     []*ir.Phi
}

// Emit generates LLVM IR for a module.
func Emit(m *ir.Module, opts Options) (string, error) {
	if errs := ir.Verify(m); len(errs) > 0 {
		return "", fmt.Errorf("llvm: invalid IR: %v", errs)
	}
	e := &emitter{mod: m, opts: opts, strs: map[string]int{}, decls: map[string]string{}, aliasOf: map[*ir.Reg]ir.Value{}}
	fileName := "<unknown>"
	if m.File != nil {
		fileName = m.File.Name
	}
	e.fileStr = e.strGlobal(fileName)

	var funcs strings.Builder
	for _, f := range m.Funcs {
		funcs.WriteString(e.function(f))
		funcs.WriteString("\n")
	}

	fmt.Fprintf(&e.out, "; NEX module %s\n", m.Name)
	fmt.Fprintf(&e.out, "source_filename = %s\n", quote(fileName))
	if opts.Triple != "" {
		fmt.Fprintf(&e.out, "target triple = %s\n", quote(opts.Triple))
	}
	e.out.WriteString("\n")
	for i, s := range e.strList {
		fmt.Fprintf(&e.out, "@.str.%d = private unnamed_addr constant [%d x i8] c\"%s\", align 1\n", i, len(s), escapeBytes(s))
	}
	e.out.WriteString("\n; runtime (runtime/nexrt.c)\n")
	e.out.WriteString(runtimeDecls)
	if len(e.decls) > 0 {
		e.out.WriteString("\n; intrinsics\n")
		var names []string
		for n := range e.decls {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			e.out.WriteString(e.decls[n] + "\n")
		}
	}
	e.out.WriteString("\n")
	e.out.WriteString(funcs.String())
	if m.Entry != nil {
		fmt.Fprintf(&e.out, "define void @%s() {\n  call void %s()\n  ret void\n}\n\n", EntrySymbol, funcName(m.Entry))
	}
	e.out.WriteString("attributes #0 = { cold noreturn nounwind }\n")
	// NEX functions never unwind: a panic calls nex_panic, which exits.
	e.out.WriteString("attributes #1 = { nounwind }\n")
	return e.out.String(), nil
}

const runtimeDecls = `declare void @nex_print_str(ptr, i64)
declare void @nex_print_i64(i64)
declare void @nex_print_u64(i64)
declare void @nex_print_f32(float)
declare void @nex_print_f64(double)
declare void @nex_print_bool(i32)
declare void @nex_print_char(i32)
declare void @nex_print_newline()
declare i32 @nex_str_eq(ptr, i64, ptr, i64)
declare void @nex_panic(ptr, i64, ptr, i64, i32, i32) #0
`

func quote(s string) string { return "\"" + escapeBytes(s) + "\"" }

func escapeBytes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x20 && c < 0x7F && c != '"' && c != '\\' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "\\%02X", c)
		}
	}
	return b.String()
}

func funcName(f *ir.Func) string { return "@" + quote(f.Name) }

// strGlobal interns a string constant and returns its global name.
func (e *emitter) strGlobal(s string) string {
	i, ok := e.strs[s]
	if !ok {
		i = len(e.strList)
		e.strs[s] = i
		e.strList = append(e.strList, s)
	}
	return fmt.Sprintf("@.str.%d", i)
}

func llType(t ir.Type) string {
	switch t.Kind {
	case ir.TArray:
		return fmt.Sprintf("[%d x %s]", t.Len, llType(t.Element()))
	case ir.TVoid:
		return "void"
	case ir.TBool:
		return "i1"
	case ir.TInt:
		return fmt.Sprintf("i%d", t.Bits)
	case ir.TChar:
		return "i32"
	case ir.TFloat:
		if t.Bits == 32 {
			return "float"
		}
		return "double"
	case ir.TStr:
		return "{ ptr, i64 }"
	}
	return "void"
}

func signExtend(v uint64, bits int) int64 {
	if bits >= 64 {
		return int64(v)
	}
	shift := 64 - bits
	return int64(v<<shift) >> shift
}

func (e *emitter) constStr(c *ir.Const) string {
	switch c.T.Kind {
	case ir.TBool:
		if c.Int != 0 {
			return "true"
		}
		return "false"
	case ir.TInt:
		return fmt.Sprint(signExtend(c.Int, c.T.Bits))
	case ir.TChar:
		return fmt.Sprint(c.Int)
	case ir.TFloat:
		f := c.Float
		if c.T.Bits == 32 {
			f = float64(float32(f))
		}
		return fmt.Sprintf("0x%016X", math.Float64bits(f))
	case ir.TStr:
		if c.Str == "" {
			return "{ ptr null, i64 0 }"
		}
		return fmt.Sprintf("{ ptr %s, i64 %d }", e.strGlobal(c.Str), len(c.Str))
	}
	return "undef"
}

func (e *emitter) val(v ir.Value) string {
	switch v := v.(type) {
	case *ir.Reg:
		if a, ok := e.aliasOf[v]; ok {
			return e.val(a)
		}
		return "%r" + strconv.Itoa(v.ID)
	case *ir.Const:
		return e.constStr(v)
	}
	return "undef"
}

func (e *emitter) typed(v ir.Value) string { return llType(v.Type()) + " " + e.val(v) }

func (e *emitter) newTmp() string {
	e.tmp++
	return fmt.Sprintf("%%t%d", e.tmp)
}

func (e *emitter) newLabel(prefix string) string {
	e.tmp++
	return fmt.Sprintf("%s.%d", prefix, e.tmp)
}

func (e *emitter) line(format string, args ...any) {
	e.body.WriteString("  ")
	fmt.Fprintf(&e.body, format, args...)
	e.body.WriteString("\n")
}

func (e *emitter) intrinsic(name, decl string) string {
	e.decls[name] = decl
	return "@" + name
}

func regName(r *ir.Reg) string { return fmt.Sprintf("%%r%d", r.ID) }

func blockName(b *ir.Block) string { return fmt.Sprintf("bb%d", b.ID) }

func localName(l *ir.Local) string { return fmt.Sprintf("%%l%d", l.ID) }

func (e *emitter) function(f *ir.Func) string {
	e.fn = f
	e.body.Reset()
	e.tmp = 0
	e.panics = nil
	e.endLabel = map[*ir.Block]string{}
	e.phis = nil
	e.precomputeAliases(f)

	var params []string
	for _, p := range f.Params {
		params = append(params, fmt.Sprintf("%s %s", llType(p.Reg.T), regName(p.Reg)))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "; %s\n", f.Name)
	fmt.Fprintf(&b, "define internal %s %s(%s) #1 {\n", llType(f.Result), funcName(f), strings.Join(params, ", "))
	b.WriteString("entry:\n")
	// Only slots that are still accessed need stack space; after slot
	// promotion (mem2reg) there are usually none.
	used := map[*ir.Local]bool{}
	for _, blk := range f.Blocks {
		for _, in := range blk.Instrs {
			switch in := in.(type) {
			case *ir.Load:
				used[in.Local] = true
			case *ir.Store:
				used[in.Local] = true
			case *ir.IndexLoad:
				used[in.Local] = true
			case *ir.IndexStore:
				used[in.Local] = true
			}
		}
	}
	for _, l := range f.Locals {
		if used[l] {
			fmt.Fprintf(&b, "  %s = alloca %s\n", localName(l), llType(l.T))
		}
	}
	fmt.Fprintf(&b, "  br label %%%s\n", blockName(f.Blocks[0]))

	for _, blk := range f.Blocks {
		fmt.Fprintf(&e.body, "%s:\n", blockName(blk))
		e.cur = blockName(blk)
		for _, in := range blk.Instrs {
			if phi, ok := in.(*ir.Phi); ok {
				// Incoming labels are known only after every block has been
				// emitted (checks split blocks), so phis are filled in last.
				e.phis = append(e.phis, phi)
				fmt.Fprintf(&e.body, "\x00phi%d\x00\n", len(e.phis)-1)
				continue
			}
			e.instr(in)
		}
		e.endLabel[blk] = e.cur
		e.term(blk.Term)
	}
	for _, p := range e.panics {
		e.body.WriteString(p)
	}
	body := e.body.String()
	if len(e.phis) > 0 {
		var r []string
		for i, phi := range e.phis {
			var edges []string
			for _, ed := range phi.Edges {
				edges = append(edges, fmt.Sprintf("[ %s, %%%s ]", e.val(ed.Val), e.endLabel[ed.Pred]))
			}
			r = append(r, fmt.Sprintf("\x00phi%d\x00", i),
				fmt.Sprintf("  %s = phi %s %s", regName(phi.Dst), llType(phi.Dst.T), strings.Join(edges, ", ")))
		}
		body = strings.NewReplacer(r...).Replace(body)
	}
	b.WriteString(body)
	b.WriteString("}\n")
	return b.String()
}

// precomputeAliases records registers defined by conversions that are
// no-ops in LLVM (same width), so that every use, including uses in blocks
// emitted before the conversion's block, refers to the original value.
func (e *emitter) precomputeAliases(f *ir.Func) {
	var defs []*ir.Conv
	for _, b := range f.Blocks {
		for _, in := range b.Instrs {
			if c, ok := in.(*ir.Conv); ok && convIsNoop(c) {
				defs = append(defs, c)
			}
		}
	}
	// Chains (a conversion of a conversion) resolve in any order because
	// val() consults the alias map recursively at use time.
	for _, c := range defs {
		e.aliasOf[c.Dst] = c.X
	}
}

func convIsNoop(in *ir.Conv) bool {
	from, to := in.X.Type(), in.Dst.T
	switch in.Kind {
	case ir.ConvIntToInt, ir.ConvCharToInt, ir.ConvBoolToInt, ir.ConvU8ToChar:
		return intBits(from) == intBits(to)
	case ir.ConvFloatToFloat:
		return from.Bits == to.Bits
	}
	return false
}

func intBits(t ir.Type) int {
	if t.Kind == ir.TBool {
		return 1
	}
	return t.Bits
}

// panicCall emits a call to nex_panic with a constant message.
func (e *emitter) panicCall(sb *strings.Builder, msgPtr, msgLen string, sp source.Span) {
	line, col := 0, 0
	if e.mod.File != nil {
		p := e.mod.File.Position(sp.Start)
		line, col = p.Line, p.Column
	}
	name := "<unknown>"
	if e.mod.File != nil {
		name = e.mod.File.Name
	}
	fmt.Fprintf(sb, "  call void @nex_panic(ptr %s, i64 %s, ptr %s, i64 %d, i32 %d, i32 %d)\n  unreachable\n",
		msgPtr, msgLen, e.fileStr, len(name), line, col)
}

// check emits `br i1 cond, label %panic, label %cont` where the panic
// block reports msg, and continues emission in %cont.
func (e *emitter) check(cond, msg string, sp source.Span) {
	pl := e.newLabel("panic")
	cl := e.newLabel("ok")
	e.line("br i1 %s, label %%%s, label %%%s", cond, pl, cl)
	var sb strings.Builder
	fmt.Fprintf(&sb, "%s:\n", pl)
	e.panicCall(&sb, e.strGlobal(msg), fmt.Sprint(len(msg)), sp)
	e.panics = append(e.panics, sb.String())
	fmt.Fprintf(&e.body, "%s:\n", cl)
	e.cur = cl
}

func (e *emitter) instr(in ir.Instr) {
	switch in := in.(type) {
	case *ir.ArrayMake:
		if len(in.Elems) == 0 {
			e.line("%s = freeze %s zeroinitializer", regName(in.Dst), llType(in.Dst.T))
			break
		}
		prev := "poison"
		for i, v := range in.Elems {
			dst := regName(in.Dst)
			if i != len(in.Elems)-1 {
				dst = e.newTmp()
			}
			e.line("%s = insertvalue %s %s, %s, %d", dst, llType(in.Dst.T), prev, e.typed(v), i)
			prev = dst
		}
	case *ir.IndexLoad:
		ptr := e.arrayPointer(in.Local, in.Index, in.Pos())
		e.line("%s = load %s, ptr %s", regName(in.Dst), llType(in.Dst.T), ptr)
	case *ir.IndexStore:
		ptr := e.arrayPointer(in.Local, in.Index, in.Pos())
		e.line("store %s, ptr %s", e.typed(in.Val), ptr)
	case *ir.Load:
		e.line("%s = load %s, ptr %s", regName(in.Dst), llType(in.Dst.T), localName(in.Local))
	case *ir.Store:
		e.line("store %s, ptr %s", e.typed(in.Val), localName(in.Local))
	case *ir.Binary:
		e.binary(in)
	case *ir.Unary:
		e.unary(in)
	case *ir.Conv:
		e.conv(in)
	case *ir.Call:
		var args []string
		for _, a := range in.Args {
			args = append(args, e.typed(a))
		}
		if in.Dst != nil {
			e.line("%s = call %s %s(%s)", regName(in.Dst), llType(in.Dst.T), funcName(in.Func), strings.Join(args, ", "))
		} else {
			e.line("call void %s(%s)", funcName(in.Func), strings.Join(args, ", "))
		}
	case *ir.Print:
		if in.Val != nil {
			e.print(in.Val)
		}
		if in.Newline {
			e.line("call void @nex_print_newline()")
		}
	}
}

// arrayPointer emits the mandatory unsigned bounds check before deriving a pointer.
func (e *emitter) arrayPointer(l *ir.Local, i ir.Value, sp source.Span) string {
	if c, ok := i.(*ir.Const); !ok || c.Int >= uint64(l.T.Len) {
		bad := e.newTmp()
		e.line("%s = icmp uge i64 %s, %d", bad, e.val(i), l.T.Len)
		e.check(bad, "index out of bounds", sp)
	}
	ptr := e.newTmp()
	e.line("%s = getelementptr %s, ptr %s, i64 0, i64 %s", ptr, llType(l.T), localName(l), e.val(i))
	return ptr
}

func (e *emitter) print(v ir.Value) {
	t := v.Type()
	switch t.Kind {
	case ir.TStr:
		p, n := e.newTmp(), e.newTmp()
		e.line("%s = extractvalue %s, 0", p, e.typed(v))
		e.line("%s = extractvalue %s, 1", n, e.typed(v))
		e.line("call void @nex_print_str(ptr %s, i64 %s)", p, n)
	case ir.TInt:
		x := e.val(v)
		if t.Bits < 64 {
			x = e.newTmp()
			ext := "zext"
			if t.Signed {
				ext = "sext"
			}
			e.line("%s = %s %s to i64", x, ext, e.typed(v))
		}
		if t.Signed {
			e.line("call void @nex_print_i64(i64 %s)", x)
		} else {
			e.line("call void @nex_print_u64(i64 %s)", x)
		}
	case ir.TBool:
		x := e.newTmp()
		e.line("%s = zext i1 %s to i32", x, e.val(v))
		e.line("call void @nex_print_bool(i32 %s)", x)
	case ir.TChar:
		e.line("call void @nex_print_char(i32 %s)", e.val(v))
	case ir.TFloat:
		if t.Bits == 32 {
			e.line("call void @nex_print_f32(float %s)", e.val(v))
		} else {
			e.line("call void @nex_print_f64(double %s)", e.val(v))
		}
	}
}

func (e *emitter) binary(in *ir.Binary) {
	t := in.X.Type()
	lt := llType(t)
	x, y := e.val(in.X), e.val(in.Y)
	dst := regName(in.Dst)
	sp := in.Span

	if t.Kind == ir.TStr {
		xp, xn, yp, yn, r := e.newTmp(), e.newTmp(), e.newTmp(), e.newTmp(), e.newTmp()
		e.line("%s = extractvalue %s, 0", xp, e.typed(in.X))
		e.line("%s = extractvalue %s, 1", xn, e.typed(in.X))
		e.line("%s = extractvalue %s, 0", yp, e.typed(in.Y))
		e.line("%s = extractvalue %s, 1", yn, e.typed(in.Y))
		e.line("%s = call i32 @nex_str_eq(ptr %s, i64 %s, ptr %s, i64 %s)", r, xp, xn, yp, yn)
		if in.Op == ir.OpEq {
			e.line("%s = icmp ne i32 %s, 0", dst, r)
		} else {
			e.line("%s = icmp eq i32 %s, 0", dst, r)
		}
		return
	}

	if t.Kind == ir.TFloat {
		ops := map[ir.Op]string{ir.OpAdd: "fadd", ir.OpSub: "fsub", ir.OpMul: "fmul", ir.OpDiv: "fdiv", ir.OpRem: "frem"}
		cmps := map[ir.Op]string{ir.OpEq: "oeq", ir.OpNe: "une", ir.OpLt: "olt", ir.OpLe: "ole", ir.OpGt: "ogt", ir.OpGe: "oge"}
		if op, ok := ops[in.Op]; ok {
			e.line("%s = %s %s %s, %s", dst, op, lt, x, y)
		} else {
			e.line("%s = fcmp %s %s %s, %s", dst, cmps[in.Op], lt, x, y)
		}
		return
	}

	signed := t.Kind == ir.TInt && t.Signed
	if in.Op.IsCompare() {
		preds := map[ir.Op][2]string{
			ir.OpEq: {"eq", "eq"}, ir.OpNe: {"ne", "ne"}, ir.OpLt: {"ult", "slt"},
			ir.OpLe: {"ule", "sle"}, ir.OpGt: {"ugt", "sgt"}, ir.OpGe: {"uge", "sge"},
		}
		i := 0
		if signed {
			i = 1
		}
		e.line("%s = icmp %s %s %s, %s", dst, preds[in.Op][i], lt, x, y)
		return
	}

	switch in.Op {
	case ir.OpAddWrap, ir.OpSubWrap, ir.OpMulWrap:
		op := map[ir.Op]string{ir.OpAddWrap: "add", ir.OpSubWrap: "sub", ir.OpMulWrap: "mul"}[in.Op]
		e.line("%s = %s%s %s %s, %s", dst, op, noWrapFlags(in.Safe, signed), lt, x, y)
		return
	case ir.OpAdd, ir.OpSub, ir.OpMul:
		if t.Kind == ir.TBool {
			break
		}
		name := map[ir.Op]string{ir.OpAdd: "add", ir.OpSub: "sub", ir.OpMul: "mul"}[in.Op]
		if in.Safe.Has(ir.NoOverflow) {
			// Proven not to overflow: no check, and LLVM may rely on it.
			e.line("%s = %s%s %s %s, %s", dst, name, noWrapFlags(in.Safe, signed), lt, x, y)
			return
		}
		if e.opts.WrapOverflow {
			e.line("%s = %s %s %s, %s", dst, name, lt, x, y)
			return
		}
		if in.Op == ir.OpMul && e.mulByConstant(in, t, dst, sp) {
			return
		}
		s := "u"
		if signed {
			s = "s"
		}
		intr := fmt.Sprintf("llvm.%s%s.with.overflow.%s", s, name, lt)
		fn := e.intrinsic(intr, fmt.Sprintf("declare { %s, i1 } @%s(%s, %s)", lt, intr, lt, lt))
		pair, ovf := e.newTmp(), e.newTmp()
		e.line("%s = call { %s, i1 } %s(%s %s, %s %s)", pair, lt, fn, lt, x, lt, y)
		e.line("%s = extractvalue { %s, i1 } %s, 1", ovf, lt, pair)
		e.check(ovf, "arithmetic overflow", sp)
		e.line("%s = extractvalue { %s, i1 } %s, 0", dst, lt, pair)
		return
	case ir.OpDiv, ir.OpRem:
		if !in.Safe.Has(ir.NonZeroDivisor) {
			zero := e.newTmp()
			e.line("%s = icmp eq %s %s, 0", zero, lt, y)
			e.check(zero, "division by zero", sp)
		}
		if signed && !in.Safe.Has(ir.NoDivOverflow) {
			min := fmt.Sprint(-(int64(1) << (t.Bits - 1)))
			if t.Bits == 64 {
				min = "-9223372036854775808"
			}
			a, b, c := e.newTmp(), e.newTmp(), e.newTmp()
			e.line("%s = icmp eq %s %s, %s", a, lt, x, min)
			e.line("%s = icmp eq %s %s, -1", b, lt, y)
			e.line("%s = and i1 %s, %s", c, a, b)
			e.check(c, "arithmetic overflow", sp)
		}
		op := map[bool]map[ir.Op]string{
			true:  {ir.OpDiv: "sdiv", ir.OpRem: "srem"},
			false: {ir.OpDiv: "udiv", ir.OpRem: "urem"},
		}[signed][in.Op]
		e.line("%s = %s %s %s, %s", dst, op, lt, x, y)
		return
	case ir.OpShl, ir.OpShr:
		if !in.Safe.Has(ir.ShiftInRange) {
			big := e.newTmp()
			e.line("%s = icmp uge %s %s, %d", big, lt, y, t.Bits)
			e.check(big, "shift amount out of range", sp)
		}
		op := "shl"
		if in.Op == ir.OpShr {
			op = "lshr"
			if signed {
				op = "ashr"
			}
		}
		e.line("%s = %s %s %s, %s", dst, op, lt, x, y)
		return
	}
	op := map[ir.Op]string{ir.OpAnd: "and", ir.OpOr: "or", ir.OpXor: "xor"}[in.Op]
	e.line("%s = %s %s %s, %s", dst, op, lt, x, y)
}

// noWrapFlags returns LLVM's nuw/nsw flag for an operation proven not to
// overflow, or "".
func noWrapFlags(s ir.Safety, signed bool) string {
	if !s.Has(ir.NoOverflow) {
		return ""
	}
	if signed {
		return " nsw"
	}
	return " nuw"
}

// mulByConstant emits a checked multiplication by a constant c as a range
// test on the other operand followed by a no-wrap multiplication:
//
//	x * c overflows  <=>  x is outside [ceil(MIN/c), floor(MAX/c)]  (c > 0)
//
// This has exactly the semantics of the overflow intrinsic (the same panic
// in the same place), but the test does not depend on the product, so on
// the hot path the multiplication can be strength-reduced by LLVM (shift,
// lea) instead of being a full multiply whose flags are inspected. It
// reports false (emitting nothing) when the pattern does not apply.
func (e *emitter) mulByConstant(in *ir.Binary, t ir.Type, dst string, sp source.Span) bool {
	xv, cv := in.X, in.Y
	if _, ok := xv.(*ir.Const); ok {
		xv, cv = cv, xv
	}
	c, ok := cv.(*ir.Const)
	if !ok {
		return false
	}
	if _, isConst := xv.(*ir.Const); isConst {
		return false // both constant: left to the generic path
	}
	lt := llType(t)
	x := e.val(xv)
	w := t.Bits
	flag := ""
	if t.Signed {
		k := signExtend(c.Int, w)
		if k <= 0 {
			return false // c = 0 never overflows; c < 0 has asymmetric bounds
		}
		maxV := int64(uint64(1)<<(w-1) - 1)
		minV := -maxV - 1
		hi := maxV / k
		lo := minV / k // Go truncates toward zero: ceil for negative quotients
		if lo == minV && hi == maxV {
			return false // c == 1
		}
		// x in [lo, hi]  <=>  (x - lo) <=u (hi - lo)
		d, ovf := e.newTmp(), e.newTmp()
		e.line("%s = sub %s %s, %d", d, lt, x, lo)
		e.line("%s = icmp ugt %s %s, %d", ovf, lt, d, uint64(hi-lo))
		e.check(ovf, "arithmetic overflow", sp)
		flag = " nsw"
	} else {
		k := c.Int
		if k <= 1 {
			return false
		}
		maxV := uint64(math.MaxUint64)
		if w < 64 {
			maxV = uint64(1)<<w - 1
		}
		hi := maxV / k
		ovf := e.newTmp()
		// Unsigned constants above the signed range print as negative in
		// LLVM's two's complement notation.
		e.line("%s = icmp ugt %s %s, %d", ovf, lt, x, signExtend(hi, w))
		e.check(ovf, "arithmetic overflow", sp)
		flag = " nuw"
	}
	e.line("%s = mul%s %s %s, %s", dst, flag, lt, x, e.val(cv))
	return true
}

func (e *emitter) unary(in *ir.Unary) {
	t := in.X.Type()
	lt := llType(t)
	dst := regName(in.Dst)
	x := e.val(in.X)
	switch {
	case in.Op == ir.OpNeg && t.Kind == ir.TFloat:
		e.line("%s = fneg %s %s", dst, lt, x)
	case in.Op == ir.OpNeg && in.Safe.Has(ir.NoOverflow):
		e.line("%s = sub nsw %s 0, %s", dst, lt, x)
	case in.Op == ir.OpNeg && e.opts.WrapOverflow:
		e.line("%s = sub %s 0, %s", dst, lt, x)
	case in.Op == ir.OpNeg:
		intr := "llvm.ssub.with.overflow." + lt
		fn := e.intrinsic(intr, fmt.Sprintf("declare { %s, i1 } @%s(%s, %s)", lt, intr, lt, lt))
		pair, ovf := e.newTmp(), e.newTmp()
		e.line("%s = call { %s, i1 } %s(%s 0, %s %s)", pair, lt, fn, lt, lt, x)
		e.line("%s = extractvalue { %s, i1 } %s, 1", ovf, lt, pair)
		e.check(ovf, "arithmetic overflow", in.Span)
		e.line("%s = extractvalue { %s, i1 } %s, 0", dst, lt, pair)
	case t.Kind == ir.TBool:
		e.line("%s = xor i1 %s, true", dst, x)
	default:
		e.line("%s = xor %s %s, -1", dst, lt, x)
	}
}

func (e *emitter) conv(in *ir.Conv) {
	from, to := in.X.Type(), in.Dst.T
	lf, lt := llType(from), llType(to)
	dst := regName(in.Dst)
	x := e.val(in.X)
	if convIsNoop(in) {
		return // uses of in.Dst refer to in.X (see precomputeAliases)
	}
	switch in.Kind {
	case ir.ConvIntToInt, ir.ConvCharToInt, ir.ConvBoolToInt, ir.ConvU8ToChar:
		fb, tb := intBits(from), intBits(to)
		signedSrc := from.Kind == ir.TInt && from.Signed
		switch {
		case fb == tb:
		case fb > tb:
			e.line("%s = trunc %s %s to %s", dst, lf, x, lt)
		case signedSrc:
			e.line("%s = sext %s %s to %s", dst, lf, x, lt)
		default:
			e.line("%s = zext %s %s to %s", dst, lf, x, lt)
		}
	case ir.ConvIntToFloat:
		op := "uitofp"
		if from.Signed {
			op = "sitofp"
		}
		e.line("%s = %s %s %s to %s", dst, op, lf, x, lt)
	case ir.ConvFloatToInt:
		s := "u"
		if to.Signed {
			s = "s"
		}
		fsuf := "f64"
		if from.Bits == 32 {
			fsuf = "f32"
		}
		intr := fmt.Sprintf("llvm.fpto%si.sat.%s.%s", s, lt, fsuf)
		fn := e.intrinsic(intr, fmt.Sprintf("declare %s @%s(%s)", lt, intr, lf))
		e.line("%s = call %s %s(%s %s)", dst, lt, fn, lf, x)
	case ir.ConvFloatToFloat:
		switch {
		case from.Bits < to.Bits:
			e.line("%s = fpext %s %s to %s", dst, lf, x, lt)
		default:
			e.line("%s = fptrunc %s %s to %s", dst, lf, x, lt)
		}
	}
}

func (e *emitter) term(t ir.Term) {
	switch t := t.(type) {
	case *ir.Ret:
		if t.Val == nil {
			e.line("ret void")
		} else {
			e.line("ret %s", e.typed(t.Val))
		}
	case *ir.Jump:
		e.line("br label %%%s", blockName(t.Target))
	case *ir.Branch:
		e.line("br i1 %s, label %%%s, label %%%s", e.val(t.Cond), blockName(t.Then), blockName(t.Else))
	case *ir.Panic:
		p, n := e.newTmp(), e.newTmp()
		e.line("%s = extractvalue %s, 0", p, e.typed(t.Msg))
		e.line("%s = extractvalue %s, 1", n, e.typed(t.Msg))
		var sb strings.Builder
		e.panicCall(&sb, p, n, t.Span)
		e.body.WriteString(sb.String())
	case *ir.Unreachable:
		e.line("unreachable")
	}
}
