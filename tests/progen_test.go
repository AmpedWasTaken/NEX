package tests

import (
	"flag"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// Property-based differential testing of the optimizer.
//
// genProgram writes a random, well-typed NEX program: several functions
// over all integer types and f64, with loops, conditionals, short-circuit
// conditions, checked and wrapping arithmetic, division, remainders,
// shifts, casts, calls, bounded recursion (tail and non-tail) and printing.
// Values are biased toward type boundaries so that overflow, division by
// zero, MIN / -1 and oversized shifts happen regularly. Each program is run
// unoptimized and at O1-O3 in the reference interpreter; any difference in
// output or panic (message and location), any invalid IR and any Safety bit
// contradicted at run time fails the test with the program's source.
//
// -progen.n sets the number of programs (default 300; CI can raise it) and
// -progen.seed the first seed.

var (
	progenN    = flag.Int("progen.n", 300, "number of random programs for TestRandomPrograms")
	progenSeed = flag.Int64("progen.seed", 1, "first seed for TestRandomPrograms")
)

var intTypes = []string{"i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64"}

type genFunc struct {
	name   string
	params []string // types
	result string
}

type genVar struct {
	name string
	typ  string
	mut  bool
}

type gen struct {
	r      *rand.Rand
	b      strings.Builder
	indent int
	funcs  []genFunc
	scopes [][]genVar
	nvar   int
	cur    *genFunc
	loops  int // nesting of loops (for break/continue)
	budget int // remaining statements in this function
}

func (g *gen) line(format string, args ...any) {
	g.b.WriteString(strings.Repeat("    ", g.indent))
	fmt.Fprintf(&g.b, format, args...)
	g.b.WriteString("\n")
}

func bits(t string) int {
	switch t {
	case "i8", "u8":
		return 8
	case "i16", "u16":
		return 16
	case "i32", "u32":
		return 32
	}
	return 64
}

func signed(t string) bool { return t[0] == 'i' }

// lit returns a run-time value of type t: a literal passed through an
// identity function, so that the front end cannot fold (and reject)
// constant expressions that would trap. After inlining, the optimizer sees
// the constants and must fold them without folding away traps.
func (g *gen) lit(t string) string {
	return fmt.Sprintf("k%s(%s)", t, g.rawLit(t))
}

// rawLit returns a literal of type t, biased toward interesting values.
func (g *gen) rawLit(t string) string {
	if t == "f64" {
		vals := []string{"0.0", "1.0", "-1.5", "0.1", "1e300", "-2.5e-8", "3.0", "1e19"}
		return vals[g.r.Intn(len(vals))]
	}
	if t == "bool" {
		if g.r.Intn(2) == 0 {
			return "true"
		}
		return "false"
	}
	w := bits(t)
	_ = w
	var v string
	switch g.r.Intn(8) {
	case 0: // maximum
		if signed(t) {
			v = fmt.Sprint(uint64(1)<<(w-1) - 1)
		} else if w == 64 {
			v = "18446744073709551615"
		} else {
			v = fmt.Sprint(uint64(1)<<w - 1)
		}
	case 1: // minimum or zero
		if signed(t) {
			return fmt.Sprintf("(-%d%s - 1)", uint64(1)<<(w-1)-1, t)
		}
		v = "0"
	case 2:
		v = fmt.Sprint(g.r.Intn(3)) // 0, 1, 2
	case 3:
		if signed(t) {
			return fmt.Sprintf("(-%d%s)", 1+g.r.Intn(5), t)
		}
		v = fmt.Sprint(1 + g.r.Intn(5))
	default:
		v = fmt.Sprint(g.r.Intn(100))
	}
	return v + t
}

func (g *gen) vars(t string, mutOnly bool) []genVar {
	var out []genVar
	for _, s := range g.scopes {
		for _, v := range s {
			if v.typ == t && (!mutOnly || v.mut) {
				out = append(out, v)
			}
		}
	}
	return out
}

func (g *gen) newVar(t string, mut bool) string {
	g.nvar++
	name := fmt.Sprintf("v%d", g.nvar)
	g.scopes[len(g.scopes)-1] = append(g.scopes[len(g.scopes)-1], genVar{name, t, mut})
	return name
}

func (g *gen) randType() string {
	if g.r.Intn(12) == 0 {
		return "f64"
	}
	return intTypes[g.r.Intn(len(intTypes))]
}

// expr returns an expression of type t.
func (g *gen) expr(t string, depth int) string {
	if depth <= 0 || g.r.Intn(4) == 0 {
		if vs := g.vars(t, false); len(vs) > 0 && g.r.Intn(3) > 0 {
			return vs[g.r.Intn(len(vs))].name
		}
		return g.lit(t)
	}
	if t == "bool" {
		return g.cond(depth)
	}
	switch g.r.Intn(10) {
	case 0, 1, 2:
		ops := []string{"+", "-", "*", "/", "%"}
		if t != "f64" {
			ops = append(ops, "+%", "-%", "*%", "&", "|", "^", "<<", ">>", "+", "-")
		}
		op := ops[g.r.Intn(len(ops))]
		if op == "/" || op == "%" {
			if t != "f64" && g.r.Intn(3) == 0 {
				// A constant divisor, sometimes zero or -1.
				d := g.rawLit(t)
				return fmt.Sprintf("(%s %s %s)", g.expr(t, depth-1), op, d)
			}
		}
		if op == "<<" || op == ">>" {
			amt := fmt.Sprintf("%d%s", g.r.Intn(bits(t)+2), t)
			if g.r.Intn(3) == 0 {
				amt = g.expr(t, depth-1)
			}
			return fmt.Sprintf("(%s %s %s)", g.expr(t, depth-1), op, amt)
		}
		return fmt.Sprintf("(%s %s %s)", g.expr(t, depth-1), op, g.expr(t, depth-1))
	case 3:
		if t == "f64" || signed(t) {
			return fmt.Sprintf("(-%s)", g.expr(t, depth-1))
		}
		return fmt.Sprintf("(!%s)", g.expr(t, depth-1))
	case 4:
		from := g.randType()
		if from == t {
			return g.expr(t, depth-1)
		}
		return fmt.Sprintf("(%s as %s)", g.expr(from, depth-1), t)
	case 5:
		var cands []genFunc
		for _, f := range g.funcs {
			if f.result == t {
				cands = append(cands, f)
			}
		}
		if len(cands) > 0 {
			f := cands[g.r.Intn(len(cands))]
			var args []string
			for _, p := range f.params {
				args = append(args, g.expr(p, depth-1))
			}
			return fmt.Sprintf("%s(%s)", f.name, strings.Join(args, ", "))
		}
		return g.lit(t)
	case 6:
		return fmt.Sprintf("(if %s { %s } else { %s })", g.cond(depth-1), g.expr(t, depth-1), g.expr(t, depth-1))
	default:
		if vs := g.vars(t, false); len(vs) > 0 {
			return vs[g.r.Intn(len(vs))].name
		}
		return g.lit(t)
	}
}

func (g *gen) cond(depth int) string {
	if depth <= 0 {
		return g.lit("bool")
	}
	switch g.r.Intn(6) {
	case 0:
		return fmt.Sprintf("(%s && %s)", g.cond(depth-1), g.cond(depth-1))
	case 1:
		return fmt.Sprintf("(%s || %s)", g.cond(depth-1), g.cond(depth-1))
	case 2:
		return fmt.Sprintf("(!%s)", g.cond(depth-1))
	default:
		t := intTypes[g.r.Intn(len(intTypes))]
		ops := []string{"<", "<=", ">", ">=", "==", "!="}
		return fmt.Sprintf("(%s %s %s)", g.expr(t, depth-1), ops[g.r.Intn(len(ops))], g.expr(t, depth-1))
	}
}

func (g *gen) block(depth int) {
	g.indent++
	g.scopes = append(g.scopes, nil)
	n := 1 + g.r.Intn(4)
	for i := 0; i < n && g.budget > 0; i++ {
		g.stmt(depth)
	}
	g.scopes = g.scopes[:len(g.scopes)-1]
	g.indent--
}

func (g *gen) stmt(depth int) {
	g.budget--
	switch k := g.r.Intn(12); {
	case k <= 2:
		t := g.randType()
		mut := g.r.Intn(2) == 0
		e := g.expr(t, 3)
		kw := "let"
		if mut {
			kw = "let mut"
		}
		g.line("%s %s: %s = %s", kw, g.newVar(t, mut), t, e)
	case k <= 4:
		t := g.randType()
		vs := g.vars(t, true)
		if len(vs) == 0 {
			g.line("println(%s)", g.expr(t, 2))
			return
		}
		v := vs[g.r.Intn(len(vs))]
		ops := []string{"=", "+=", "-=", "*="}
		if t != "f64" {
			ops = append(ops, "/=", "%=", "&=", "|=", "^=")
		}
		g.line("%s %s %s", v.name, ops[g.r.Intn(len(ops))], g.expr(t, 2))
	case k == 5:
		t := g.randType()
		g.line("println(%s)", g.expr(t, 3))
	case k == 6 && depth > 0:
		g.line("if %s {", g.cond(2))
		g.block(depth - 1)
		if g.r.Intn(2) == 0 {
			g.line("} else {")
			g.block(depth - 1)
		}
		g.line("}")
	case k == 7 && depth > 0:
		// A bounded while loop.
		c := g.newVar("u32", true)
		g.line("let mut %s: u32 = 0", c)
		g.line("while %s < %du32 {", c, g.r.Intn(6))
		g.loops++
		g.indent++
		g.line("%s += 1", c)
		g.indent--
		g.block(depth - 1)
		g.loops--
		g.line("}")
	case k == 8 && depth > 0:
		t := intTypes[g.r.Intn(len(intTypes))]
		lo := g.rawLit(t)
		hi := fmt.Sprintf("(%s %% 6%s)", g.expr(t, 1), t)
		if g.r.Intn(2) == 0 {
			hi = g.rawLit(t)
			if g.r.Intn(2) == 0 {
				lo = "0" + t
				hi = fmt.Sprintf("%d%s", g.r.Intn(6), t)
			}
		}
		incl := ".."
		if g.r.Intn(3) == 0 {
			incl = "..="
		}
		// Keep loops short even at type boundaries: break after a few rounds.
		cnt := g.newVar("u32", true)
		g.line("let mut %s: u32 = 0", cnt)
		g.scopes = append(g.scopes, nil)
		iv := g.newVar(t, false)
		g.line("for %s in %s%s%s {", iv, lo, incl, hi)
		g.loops++
		g.indent++
		g.line("%s += 1", cnt)
		g.line("if %s > 6u32 {", cnt)
		g.line("    break")
		g.line("}")
		g.indent--
		g.block(depth - 1)
		g.loops--
		g.scopes = g.scopes[:len(g.scopes)-1]
		g.line("}")
	case k == 9 && g.loops > 0:
		if g.r.Intn(2) == 0 {
			g.line("if %s {", g.cond(1))
			g.line("    break")
			g.line("}")
		} else {
			g.line("if %s {", g.cond(1))
			g.line("    continue")
			g.line("}")
		}
	case k == 10 && g.cur.result != "()":
		g.line("if %s {", g.cond(1))
		g.indent++
		g.line("return %s", g.expr(g.cur.result, 2))
		g.indent--
		g.line("}")
	default:
		t := g.randType()
		g.line("print(%s)", g.expr(t, 2))
		g.line("println(\" \")")
	}
}

// function writes a function. Recursive functions take a depth counter as
// their first parameter, so recursion is bounded.
func (g *gen) function(name string, recursive bool) genFunc {
	f := genFunc{name: name, result: g.randType()}
	if recursive {
		f.params = append(f.params, "u32")
	}
	for i := g.r.Intn(3); i > 0; i-- {
		f.params = append(f.params, g.randType())
	}
	g.cur = &f
	g.scopes = [][]genVar{nil}
	var ps []string
	for i, t := range f.params {
		ps = append(ps, fmt.Sprintf("p%d: %s", i, t))
		g.scopes[0] = append(g.scopes[0], genVar{fmt.Sprintf("p%d", i), t, false})
	}
	g.line("fn %s(%s) -> %s {", name, strings.Join(ps, ", "), f.result)
	g.indent++
	g.budget = 6 + g.r.Intn(8)
	if recursive {
		g.line("if p0 == 0u32 {")
		g.line("    return %s", g.rawLit(f.result))
		g.line("}")
	}
	g.indent--
	g.block(3)
	g.indent++
	if recursive {
		var args []string
		args = append(args, "p0 - 1u32")
		for _, t := range f.params[1:] {
			args = append(args, g.expr(t, 2))
		}
		call := fmt.Sprintf("%s(%s)", name, strings.Join(args, ", "))
		if g.r.Intn(2) == 0 {
			g.line("return %s", call) // a tail call
		} else {
			op := "+"
			if f.result != "f64" && g.r.Intn(2) == 0 {
				op = "+%"
			}
			g.line("%s %s %s", call, op, g.expr(f.result, 1))
		}
	} else {
		g.line("%s", g.expr(f.result, 3))
	}
	g.indent--
	g.line("}")
	g.line("")
	return f
}

func genProgram(seed int64) string {
	g := &gen{r: rand.New(rand.NewSource(seed))}
	for _, t := range append(append([]string(nil), intTypes...), "f64", "bool") {
		g.line("fn k%s(x: %s) -> %s {", t, t, t)
		g.line("    x")
		g.line("}")
		g.line("")
	}
	n := 1 + g.r.Intn(4)
	for i := 0; i < n; i++ {
		f := g.function(fmt.Sprintf("f%d", i), g.r.Intn(4) == 0)
		g.funcs = append(g.funcs, f)
	}
	main := genFunc{name: "main", result: "()"}
	g.cur = &main
	g.scopes = [][]genVar{nil}
	g.line("fn main() {")
	g.budget = 12
	g.block(3)
	g.indent++
	for _, f := range g.funcs {
		var args []string
		for i, p := range f.params {
			if i == 0 && p == "u32" && strings.Contains(g.b.String(), "fn "+f.name+"(p0: u32") {
				args = append(args, fmt.Sprintf("%du32", g.r.Intn(5)))
				continue
			}
			args = append(args, g.expr(p, 2))
		}
		g.line("println(%s(%s))", f.name, strings.Join(args, ", "))
	}
	g.indent--
	g.line("}")
	return g.b.String()
}

func TestRandomPrograms(t *testing.T) {
	checked, rejected := 0, 0
	var firstReject string
	for i := 0; i < *progenN; i++ {
		seed := *progenSeed + int64(i)
		src := genProgram(seed)
		u := driver.Check(source.NewFile(fmt.Sprintf("gen%d.nex", seed), []byte(src)))
		if u.Diags.HasErrors() {
			rejected++
			if firstReject == "" {
				var b strings.Builder
				for _, d := range u.Diags.All() {
					d.WriteText(&b)
				}
				firstReject = fmt.Sprintf("seed %d:\n%s\n%s", seed, src, b.String())
			}
			continue
		}
		checked++
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) {
			defer func() {
				if t.Failed() {
					t.Logf("program (seed %d):\n%s", seed, src)
				}
			}()
			differential(t, fmt.Sprintf("gen%d.nex", seed), []byte(src), seed%5 == 0)
		})
	}
	t.Logf("%d programs checked, %d rejected by the type checker", checked, rejected)
	t.Logf("differential totals: %d programs (%d panic), O2 instructions %d -> %d, checks %d -> %d, applied %v",
		diffStats.programs, diffStats.panics, diffStats.instrsBefore, diffStats.instrsAfter, diffStats.checksBefore, diffStats.checksAfter, diffStats.applied)
	// Generated programs may be rejected only for reasons the generator
	// does not model (for example a constant expression that overflows).
	if rejected*10 > checked {
		t.Fatalf("%d of %d generated programs do not type-check; first:\n%s", rejected, rejected+checked, firstReject)
	}
}
