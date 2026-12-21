package semantic

import (
	"fmt"
	"go/constant"
	gotoken "go/token"
	"math/big"
	"sort"
	"strings"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/lexer"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
	"github.com/AmpedWasTaken/NEX/compiler/types"
)

type loopCtx struct {
	broken bool
}

type checker struct {
	file    *source.File
	diags   *diagnostics.Bag
	info    *Info
	globals map[string]*Symbol
	scopes  []map[string]*Symbol
	fn      *Function
	loops   []*loopCtx
	locals  []*Symbol
	nextID  int
	inConst bool
	// generic holds the type parameters of the function being declared;
	// they resolve to Invalid silently because generics are not supported.
	generic map[string]bool
	// quiet suppresses warnings when the file already had lexical or
	// syntax errors before checking started.
	quiet bool
	// sigErrors records functions whose signatures had errors.
	sigErrors map[*Function]bool
	// syntaxErrs are the positions of lexical and syntax errors; bodySyntax
	// is set while checking a function body that contains one. Errors that
	// syntax-error recovery typically causes (a skipped `let` makes later
	// uses unknown) are not reported there.
	syntaxErrs []int
	bodySyntax bool

	constState map[*Symbol]int // 0 = unvisited, 1 = in progress, 2 = done
}

// Check type-checks a parsed file.
func Check(file *source.File, f *ast.File, diags *diagnostics.Bag) *Info {
	before := diags.ErrorCount()
	c := &checker{
		file:  file,
		diags: diags,
		info: &Info{
			Module: "main",
			Types:  map[ast.Expr]types.Type{},
			Values: map[ast.Expr]constant.Value{},
			Defs:   map[*ast.Ident]*Symbol{},
			Uses:   map[*ast.Ident]*Symbol{},
			Locals: map[ast.Node]*Symbol{},
		},
		globals:    map[string]*Symbol{},
		constState: map[*Symbol]int{},
		quiet:      before > 0,
		sigErrors:  map[*Function]bool{},
	}
	for _, d := range diags.All() {
		if d.Severity == diagnostics.Error {
			c.syntaxErrs = append(c.syntaxErrs, d.Span.Start)
		}
	}
	if f.Module != nil {
		var parts []string
		for _, id := range f.Module.Path {
			parts = append(parts, id.Name)
		}
		c.info.Module = strings.Join(parts, ".")
	}
	c.collect(f)
	for _, s := range c.info.Globals {
		if s.Kind == SymFunc {
			c.signature(s)
		}
	}
	for _, s := range c.info.Globals {
		if s.Kind == SymConst {
			c.evalConst(s)
		}
	}
	for _, fn := range c.info.Funcs {
		c.checkFunc(fn)
	}
	c.info.Complete = diags.ErrorCount() == before
	return c.info
}

// CheckMain reports NEX-E-NAME-004 if the file has no `main` function. It
// is used by the driver when building an executable.
func CheckMain(file *source.File, info *Info, diags *diagnostics.Bag) bool {
	if s := info.Lookup("main"); s != nil && s.Kind == SymFunc {
		return true
	}
	diags.Report("NEX-E-NAME-004", file, source.Span{}, "no `main` function in %s", file.Name).
		WithHelp("add an entry point: fn main() { ... }").
		WithFix(diagnostics.Maybe, "add an empty `main` function", insertAt(len(file.Content), mainStub(file.Content)))
	return false
}

// ---------------------------------------------------------------------------
// Errors

func (c *checker) errorf(code string, sp source.Span, format string, args ...any) *diagnostics.Diagnostic {
	return c.diags.Report(code, c.file, sp, format, args...)
}

func (c *checker) unsupported(n ast.Node, feature string) {
	c.errorf("NEX-E-UNSUP-001", n.Span(), "not yet supported: %s", feature).
		WithHelp("this syntax is parsed but cannot be checked or compiled yet; see STATUS.md for implemented features")
}

func (c *checker) mismatch(sp source.Span, want, got types.Type) *diagnostics.Diagnostic {
	d := c.errorf("NEX-E-TYPE-001", sp, "mismatched types: expected `%s`, found `%s`", want, got)
	if types.IsNumeric(want) && types.IsNumeric(got) {
		d.WithHelp(fmt.Sprintf("convert explicitly with `as %s`", want))
		if edits := c.castFix(sp, want.String()); edits != nil {
			d.WithFix(diagnostics.Maybe, fmt.Sprintf("convert with `as %s`", want), edits...)
		}
	}
	return d
}

// ---------------------------------------------------------------------------
// Declarations

func (c *checker) declareGlobal(s *Symbol) {
	if _, ok := Builtins[s.Name]; ok {
		c.errorf("NEX-E-NAME-005", s.Ident.Sp, "`%s` is the name of a built-in function and cannot be redefined", s.Name)
		return
	}
	if prev, ok := c.globals[s.Name]; ok {
		c.errorf("NEX-E-NAME-002", s.Ident.Sp, "`%s` is defined more than once", s.Name).
			WithNote(c.file, prev.Ident.Sp, "previous definition of `%s`", s.Name)
		return
	}
	c.globals[s.Name] = s
	c.info.Globals = append(c.info.Globals, s)
	c.info.Defs[s.Ident] = s
}

func (c *checker) collect(f *ast.File) {
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FnDecl:
			s := &Symbol{Kind: SymFunc, Name: d.Name.Name, Ident: d.Name, Fn: d, Pub: d.Pub, Type: types.Invalid}
			c.declareGlobal(s)
		case *ast.ConstDecl:
			s := &Symbol{Kind: SymConst, Name: d.Name.Name, Ident: d.Name, ConstDecl: d, Pub: d.Pub, Type: types.Invalid}
			c.declareGlobal(s)
		case *ast.TypeDecl:
			if _, ok := d.Type.(*ast.StructType); ok {
				c.unsupported(d, "struct types")
			} else {
				c.unsupported(d, "type aliases")
			}
		case *ast.EnumDecl:
			c.unsupported(d, "enums")
		case *ast.TraitDecl:
			c.unsupported(d, "traits")
		case *ast.ImplDecl:
			c.unsupported(d, "`impl` blocks")
		case *ast.UseDecl:
			c.unsupported(d, "imports (`use`)")
		}
	}
}

func (c *checker) signature(s *Symbol) {
	d := s.Fn
	fn := &Function{Decl: d, Sym: s, Result: types.Unit}
	errs := c.diags.ErrorCount()
	defer func() { c.sigErrors[fn] = c.diags.ErrorCount() > errs }()
	ft := &types.Func{Result: types.Unit}
	if len(d.Generics) > 0 {
		c.unsupported(d.Generics[0], "generic functions")
		c.generic = map[string]bool{}
		for _, g := range d.Generics {
			c.generic[g.Name.Name] = true
		}
		defer func() { c.generic = nil }()
	}
	if d.Unsafe {
		c.unsupported(d.Name, "`unsafe fn` declarations")
	}
	if d.Self != ast.NoSelf {
		c.unsupported(&ast.Base{Sp: d.SelfSpan}, "methods (`self` parameters)")
	}
	seen := map[string]*ast.Param{}
	for _, p := range d.Params {
		t := c.resolveType(p.Type)
		if prev, dup := seen[p.Name.Name]; dup && p.Name.Name != "_" {
			c.errorf("NEX-E-NAME-002", p.Name.Sp, "parameter `%s` is declared more than once", p.Name.Name).
				WithNote(c.file, prev.Name.Sp, "previous declaration")
		}
		seen[p.Name.Name] = p
		ps := &Symbol{Kind: SymParam, Name: p.Name.Name, Ident: p.Name, Type: t, Mutable: p.Mut}
		fn.Params = append(fn.Params, ps)
		ft.Params = append(ft.Params, t)
		c.info.Defs[p.Name] = ps
	}
	if d.Result != nil {
		fn.Result = c.resolveType(d.Result)
		ft.Result = fn.Result
	}
	s.Type = ft
	if s.Name == "main" && (len(d.Params) > 0 || fn.Result != types.Unit) {
		sp := d.Name.Sp
		c.errorf("NEX-E-TYPE-008", sp, "`main` must take no parameters and return nothing, but has type `%s`", ft).
			WithHelp("declare it as: fn main() { ... }")
	}
	if d.Body == nil {
		c.errorf("NEX-E-PARSE-001", d.Name.Sp, "function `%s` has no body", d.Name.Name)
	}
	c.info.Funcs = append(c.info.Funcs, fn)
}

// typeSuggestions maps common type names from other languages to NEX types.
var typeSuggestions = map[string]string{
	"int": "i32", "uint": "u32", "long": "i64", "float": "f64", "double": "f64",
	"string": "str", "boolean": "bool", "byte": "u8", "rune": "char", "float32": "f32",
	"float64": "f64", "int32": "i32", "int64": "i64", "uint8": "u8", "uint32": "u32", "uint64": "u64",
}

// plannedTypes are standard library types that exist in the design but are
// not implemented yet.
var plannedTypes = map[string]bool{
	"String": true, "Vec": true, "Vector": true, "Result": true, "Option": true, "HashMap": true,
	"Box": true, "Error": true, "Map": true, "Set": true,
}

func (c *checker) resolveType(te ast.TypeExpr) types.Type {
	switch t := te.(type) {
	case *ast.NamedType:
		if len(t.Path) == 1 && len(t.Args) == 0 {
			name := t.Path[0].Name
			if b, ok := types.ByName[name]; ok {
				return b
			}
			if c.generic[name] {
				return types.Invalid
			}
			if plannedTypes[name] {
				c.unsupported(t, fmt.Sprintf("the standard library type `%s`", name))
				return types.Invalid
			}
			d := c.errorf("NEX-E-NAME-003", t.Sp, "unknown type `%s`", name)
			s, ok := typeSuggestions[name]
			if !ok {
				s = closest(name, typeNames())
			}
			if s != "" {
				d.WithHelp(fmt.Sprintf("did you mean `%s`?", s)).
					WithFix(diagnostics.Maybe, fmt.Sprintf("replace with `%s`", s), replace(t.Sp, s))
			}
			return types.Invalid
		}
		if len(t.Args) > 0 {
			c.unsupported(t, "generic types")
		} else {
			c.unsupported(t, "qualified type paths")
		}
		return types.Invalid
	case *ast.TupleType:
		if len(t.Elems) == 0 {
			return types.Unit
		}
		c.unsupported(t, "tuple types")
	case *ast.RefType:
		c.unsupported(t, "references (`&T`)")
	case *ast.ArrayType:
		return c.resolveArray(t)
	case *ast.SliceType:
		c.unsupported(t, "slice types")
	case *ast.FnType:
		c.unsupported(t, "function types")
	case *ast.SelfType:
		c.unsupported(t, "`Self` types")
	case *ast.StructType:
		c.unsupported(t, "anonymous struct types")
	}
	return types.Invalid
}

func typeNames() []string {
	var out []string
	for n := range types.ByName {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ---------------------------------------------------------------------------
// Constants

func (c *checker) evalConst(s *Symbol) {
	switch c.constState[s] {
	case 2:
		return
	case 1:
		c.errorf("NEX-E-CONST-003", s.Ident.Sp, "constant `%s` depends on itself", s.Name)
		s.Type = types.Invalid
		c.constState[s] = 2
		return
	}
	c.constState[s] = 1
	d := s.ConstDecl
	saveConst, saveScopes, saveFn := c.inConst, c.scopes, c.fn
	c.inConst, c.scopes, c.fn = true, nil, nil
	var want types.Type
	if d.Type != nil {
		want = c.resolveType(d.Type)
	}
	errs := c.diags.ErrorCount()
	var t types.Type
	if want != nil {
		t = c.checkExprAs(d.Value, want)
		if want != types.Invalid && t != types.Invalid {
			t = want
		}
	} else {
		t = c.checkExpr(d.Value, nil)
	}
	c.inConst, c.scopes, c.fn = saveConst, saveScopes, saveFn
	if c.constState[s] == 2 { // a cycle was reported while evaluating
		return
	}
	c.constState[s] = 2
	s.Type = t
	if t == types.Invalid || c.diags.ErrorCount() > errs {
		// The initializer already has errors; do not add more.
		s.Type = types.Invalid
		return
	}
	if !(t == types.Bool || t == types.Char || t == types.Str || types.IsNumeric(t)) {
		c.errorf("NEX-E-CONST-001", d.Value.Span(), "constants of type `%s` are not supported", t).
			WithHelp("constants may be booleans, characters, strings, integers or floats")
		s.Type = types.Invalid
		return
	}
	v, ok := c.info.Values[d.Value]
	if !ok {
		c.errorf("NEX-E-CONST-001", d.Value.Span(), "the value of constant `%s` is not a constant expression", s.Name).
			WithHelp("use literals, other constants, operators and `as` casts")
		s.Type = types.Invalid
		return
	}
	s.Value = v
}

func (c *checker) setValue(e ast.Expr, v constant.Value) {
	if v != nil {
		c.info.Values[e] = v
	}
}

func (c *checker) value(e ast.Expr) (constant.Value, bool) {
	v, ok := c.info.Values[e]
	return v, ok
}

// ---------------------------------------------------------------------------
// Scopes

func (c *checker) push() { c.scopes = append(c.scopes, map[string]*Symbol{}) }

func (c *checker) pop() { c.scopes = c.scopes[:len(c.scopes)-1] }

func (c *checker) declareLocal(s *Symbol) {
	c.nextID++
	s.ID = c.nextID
	c.info.Defs[s.Ident] = s
	if s.Name == "_" {
		return
	}
	c.scopes[len(c.scopes)-1][s.Name] = s
	c.locals = append(c.locals, s)
}

func (c *checker) lookup(name string) *Symbol {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if s, ok := c.scopes[i][name]; ok {
			return s
		}
	}
	if s, ok := c.globals[name]; ok {
		return s
	}
	if b, ok := Builtins[name]; ok {
		return &Symbol{Kind: SymBuiltin, Name: name, Builtin: b, Type: types.Invalid}
	}
	return nil
}

func (c *checker) visibleNames() []string {
	seen := map[string]bool{}
	var out []string
	add := func(n string) {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for i := len(c.scopes) - 1; i >= 0; i-- {
		for n := range c.scopes[i] {
			add(n)
		}
	}
	for n := range c.globals {
		add(n)
	}
	for n := range Builtins {
		add(n)
	}
	sort.Strings(out)
	return out
}

// closest returns the candidate with the smallest edit distance to name,
// if it is close enough to be a plausible typo.
func closest(name string, candidates []string) string {
	best, bestD := "", len(name)/2+1
	if bestD > 3 {
		bestD = 3
	}
	for _, cand := range candidates {
		if d := editDistance(name, cand); d < bestD || (d == bestD && best == "" && d <= 1) {
			best, bestD = cand, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(b)]
}

// ---------------------------------------------------------------------------
// Functions and statements

func (c *checker) checkFunc(fn *Function) {
	if fn.Decl.Body == nil {
		return
	}
	c.fn = fn
	c.locals = nil
	c.nextID = 0
	c.push()
	for _, p := range fn.Params {
		c.declareLocal(p)
	}
	body := fn.Decl.Body
	c.bodySyntax = false
	for _, pos := range c.syntaxErrs {
		if pos >= body.Sp.Start && pos < body.Sp.End {
			c.bodySyntax = true
		}
	}
	errs := c.diags.ErrorCount()
	t := c.checkBlock(body, fn.Result)
	if fn.Result != types.Unit && t == types.Unit && body.Tail == nil && !c.bodySyntax {
		end := source.Span{Start: body.Sp.End - 1, End: body.Sp.End}
		c.errorf("NEX-E-TYPE-001", end, "mismatched types: function `%s` must return `%s`, but its body ends without a value", fn.Sym.Name, fn.Result).
			WithHelp("end the body with an expression of type `" + fn.Result.String() + "`, or use `return`")
	}
	c.pop()
	if c.diags.ErrorCount() > errs || c.quiet || c.sigErrors[fn] {
		// Unused-variable warnings in a function with errors are mostly
		// noise caused by the errors themselves.
		c.fn = nil
		return
	}
	for _, s := range c.locals {
		if strings.HasPrefix(s.Name, "_") {
			continue
		}
		if !s.used {
			c.errorf("NEX-W-NAME-001", s.Ident.Sp, "%s `%s` is never used", s.Kind, s.Name).
				WithHelp(fmt.Sprintf("remove it, or rename it to `_%s`", s.Name)).
				WithFix(diagnostics.Always, fmt.Sprintf("rename to `_%s`", s.Name), insertAt(s.Ident.Sp.Start, "_"))
		} else if s.Mutable && !s.assigned {
			d := c.errorf("NEX-W-MUT-001", s.Ident.Sp, "%s `%s` is declared `mut` but never assigned", s.Kind, s.Name).
				WithHelp("remove `mut`")
			if sp, ok := c.mutSpan(s.Ident.Sp.Start); ok {
				d.WithFix(diagnostics.Always, "remove `mut`", replace(sp, ""))
			}
		}
	}
	c.fn = nil
}

// checkBlock checks a block. want is the type the context expects, or nil.
// When want is Unit the block is in statement context: its tail value, if
// any, is discarded under the same rules as an expression statement.
func (c *checker) checkBlock(b *ast.Block, want types.Type) types.Type {
	c.push()
	defer c.pop()
	diverges := false
	for _, s := range b.Stmts {
		if c.checkStmt(s) == types.Never {
			diverges = true
		}
	}
	var t types.Type
	switch {
	case b.Tail == nil && diverges:
		t = types.Never
	case b.Tail == nil:
		t = types.Unit
	case want == types.Unit:
		t = c.checkStmtExpr(b.Tail)
		if diverges {
			t = types.Never
		}
	case want != nil:
		t = c.checkExprAs(b.Tail, want)
	default:
		t = c.checkExpr(b.Tail, nil)
	}
	c.record(b, t)
	return t
}

func (c *checker) checkStmt(s ast.Stmt) types.Type {
	switch s := s.(type) {
	case *ast.LetStmt:
		return c.checkLet(s)
	case *ast.AssignStmt:
		c.checkAssign(s)
		return types.Unit
	case *ast.ExprStmt:
		return c.checkStmtExpr(s.X)
	}
	return types.Unit
}

func isBlockLike(e ast.Expr) bool {
	switch e.(type) {
	case *ast.Block, *ast.IfExpr, *ast.WhileExpr, *ast.LoopExpr, *ast.ForExpr, *ast.MatchExpr, *ast.UnsafeExpr:
		return true
	}
	return false
}

// checkStmtExpr checks an expression whose value is discarded.
func (c *checker) checkStmtExpr(e ast.Expr) types.Type {
	if isBlockLike(e) {
		return c.checkExpr(e, types.Unit)
	}
	t := c.checkExpr(e, nil)
	if t == types.Unit || t == types.Never || t == types.Invalid {
		return t
	}
	if _, isCall := e.(*ast.CallExpr); isCall {
		return types.Unit
	}
	d := c.errorf("NEX-E-TYPE-005", e.Span(), "value of type `%s` is computed but never used", t)
	if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.Eq {
		d.WithHelp("to assign, use `=`, not `==`").
			WithFix(diagnostics.Maybe, "replace `==` with `=`", replace(b.OpSpan, "="))
	} else if c.fn != nil && c.fn.Result == types.Unit && c.fn.Decl.Body.Tail == e {
		d.WithHelp(fmt.Sprintf("to return this value, declare the function's result type: `-> %s`", t)).
			WithFix(diagnostics.Maybe, fmt.Sprintf("declare the result type `%s`", t), insertAt(c.fn.Decl.Body.Sp.Start, "-> "+t.String()+" "))
	} else {
		d.WithHelp("assign it with `let`, or remove it")
	}
	return types.Unit
}

func (c *checker) checkLet(s *ast.LetStmt) types.Type {
	var want types.Type
	if s.Type != nil {
		want = c.resolveType(s.Type)
	}
	if s.Value == nil {
		c.unsupported(s, "`let` declarations without an initializer")
		return types.Unit
	}
	var t types.Type
	if want != nil {
		c.checkExprAs(s.Value, want)
		t = want
	} else {
		t = c.checkExpr(s.Value, nil)
	}
	sym := &Symbol{Kind: SymLocal, Name: s.Name.Name, Ident: s.Name, Type: t, Mutable: s.Mut}
	c.declareLocal(sym)
	c.info.Locals[s] = sym
	if c.info.Types[s.Value] == types.Never {
		return types.Never
	}
	return types.Unit
}

func (c *checker) checkAssign(s *ast.AssignStmt) {
	id, ok := s.Target.(*ast.IdentExpr)
	if !ok {
		if ix, ok := s.Target.(*ast.IndexExpr); ok {
			c.checkIndexAssign(s, ix)
			return
		}
		switch t := s.Target.(type) {
		case *ast.FieldExpr, *ast.IndexExpr, *ast.SelfExpr:
			c.unsupported(s.Target, "assignments to fields, indexes or `self`")
		case *ast.UnaryExpr:
			if t.Op == token.Star {
				c.unsupported(s.Target, "assignments through dereferences")
			}
		}
		// Other targets are not places; the parser reported them.
		return
	}
	sym := c.lookup(id.Name.Name)
	if sym == nil {
		c.unknownName(id)
		c.checkExpr(s.Value, nil)
		return
	}
	c.info.Uses[id.Name] = sym
	c.record(id, sym.Type)
	switch sym.Kind {
	case SymLocal, SymParam:
		if !sym.Mutable {
			d := c.errorf("NEX-E-MUT-001", id.Sp, "cannot assign to immutable %s `%s`", sym.Kind, sym.Name)
			if sym.Kind == SymParam {
				d.WithHelp(fmt.Sprintf("declare the parameter as `mut %s: %s`", sym.Name, sym.Type))
			} else {
				d.WithHelp(fmt.Sprintf("declare it with `let mut %s`", sym.Name))
			}
			d.WithNote(c.file, sym.Ident.Sp, "`%s` is declared here", sym.Name)
			if c.canAddMut(sym.Ident.Sp.Start) {
				d.WithFix(diagnostics.Always, fmt.Sprintf("declare `%s` as `mut`", sym.Name), insertAt(sym.Ident.Sp.Start, "mut "))
			}
		}
		sym.assigned = true
	default:
		c.errorf("NEX-E-MUT-002", id.Sp, "cannot assign to %s `%s`", sym.Kind, sym.Name)
		c.checkExpr(s.Value, nil)
		return
	}
	t := sym.Type
	vt := c.checkExprAs(s.Value, t)
	if s.Op != token.Assign && t != types.Invalid && vt != types.Invalid {
		op := token.BinaryOf(s.Op)
		if _, ok := c.binaryResult(op, t); !ok {
			c.errorf("NEX-E-TYPE-004", s.OpSpan, "operator `%s` cannot be applied to `%s`", s.Op, t)
		}
	}
}

// ---------------------------------------------------------------------------
// Expressions

func (c *checker) record(e ast.Expr, t types.Type) types.Type {
	c.info.Types[e] = t
	return t
}

// checkExprAs checks e and reports a mismatch if its type is not
// assignable to want.
func (c *checker) checkExprAs(e ast.Expr, want types.Type) types.Type {
	t := c.checkExpr(e, want)
	if !types.AssignableTo(t, want) {
		c.mismatch(e.Span(), want, t)
	}
	return t
}

// isUntypedLiteral reports whether e is a numeric literal without a suffix,
// whose type is taken from context.
func isUntypedLiteral(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.IntLit:
		_, suf := lexer.SplitNumber(e.Text)
		return suf == ""
	case *ast.FloatLit:
		_, suf := lexer.SplitNumber(e.Text)
		return suf == ""
	case *ast.UnaryExpr:
		return e.Op == token.Minus && isUntypedLiteral(e.X)
	case *ast.ParenExpr:
		return isUntypedLiteral(e.X)
	}
	return false
}

func (c *checker) checkExpr(e ast.Expr, want types.Type) types.Type {
	t := c.checkExpr0(e, want)
	return c.record(e, t)
}

func (c *checker) checkExpr0(e ast.Expr, want types.Type) types.Type {
	switch e := e.(type) {
	case *ast.BadExpr:
		return types.Invalid
	case *ast.IntLit:
		return c.checkIntLit(e, want, false)
	case *ast.FloatLit:
		return c.checkFloatLit(e, want, false)
	case *ast.StringLit:
		c.setValue(e, constant.MakeString(e.Value))
		return types.Str
	case *ast.CharLit:
		c.setValue(e, constant.MakeInt64(int64(e.Value)))
		return types.Char
	case *ast.BoolLit:
		c.setValue(e, constant.MakeBool(e.Value))
		return types.Bool
	case *ast.UnitLit:
		return types.Unit
	case *ast.IdentExpr:
		return c.checkIdent(e)
	case *ast.ParenExpr:
		t := c.checkExpr(e.X, want)
		if v, ok := c.value(e.X); ok {
			c.setValue(e, v)
		}
		return t
	case *ast.UnaryExpr:
		return c.checkUnary(e, want)
	case *ast.BinaryExpr:
		return c.checkBinary(e, want)
	case *ast.CastExpr:
		return c.checkCast(e)
	case *ast.CallExpr:
		return c.checkCall(e)
	case *ast.Block:
		return c.checkBlock(e, want)
	case *ast.IfExpr:
		return c.checkIf(e, want)
	case *ast.WhileExpr:
		if c.constOnly(e) {
			return types.Invalid
		}
		c.checkExprAs(e.Cond, types.Bool)
		c.loops = append(c.loops, &loopCtx{})
		c.checkBlock(e.Body, types.Unit)
		c.loops = c.loops[:len(c.loops)-1]
		return types.Unit
	case *ast.LoopExpr:
		if c.constOnly(e) {
			return types.Invalid
		}
		lc := &loopCtx{}
		c.loops = append(c.loops, lc)
		c.checkBlock(e.Body, types.Unit)
		c.loops = c.loops[:len(c.loops)-1]
		if lc.broken {
			return types.Unit
		}
		return types.Never
	case *ast.ForExpr:
		return c.checkFor(e)
	case *ast.ReturnExpr:
		if c.constOnly(e) {
			return types.Invalid
		}
		if e.X != nil {
			c.checkExprAs(e.X, c.fn.Result)
		} else if c.fn.Result != types.Unit && c.fn.Result != types.Invalid {
			c.errorf("NEX-E-TYPE-001", e.Sp, "mismatched types: `return` without a value in function `%s`, which returns `%s`", c.fn.Sym.Name, c.fn.Result).
				WithHelp("return a value: `return <expr>`")
		}
		return types.Never
	case *ast.BreakExpr:
		if len(c.loops) == 0 {
			c.errorf("NEX-E-CTRL-001", e.Sp, "`break` outside of a loop")
			return types.Never
		}
		if e.X != nil {
			c.unsupported(e.X, "`break` with a value")
		}
		c.loops[len(c.loops)-1].broken = true
		return types.Never
	case *ast.ContinueExpr:
		if len(c.loops) == 0 {
			c.errorf("NEX-E-CTRL-001", e.Sp, "`continue` outside of a loop")
		}
		return types.Never
	case *ast.RefExpr:
		c.unsupported(e, "references (`&`)")
	case *ast.FieldExpr:
		c.unsupported(e, "field access and qualified names")
	case *ast.IndexExpr:
		return c.checkIndex(e)
	case *ast.TryExpr:
		c.unsupported(e, "the `?` operator")
	case *ast.StructLit:
		c.unsupported(e, "struct literals")
	case *ast.ArrayLit:
		return c.checkArray(e, want)
	case *ast.TupleExpr:
		c.unsupported(e, "tuples")
	case *ast.ClosureExpr:
		c.unsupported(e, "closures")
	case *ast.MatchExpr:
		c.unsupported(e, "`match` expressions")
	case *ast.UnsafeExpr:
		c.unsupported(e, "`unsafe` blocks")
	case *ast.SelfExpr:
		c.unsupported(e, "`self`")
	case *ast.RangeExpr:
		c.unsupported(e, "range values outside `for` loops")
	default:
		c.unsupported(e, fmt.Sprintf("%T expressions", e))
	}
	return types.Invalid
}

// constOnly reports (and returns true) when e appears in a constant
// initializer, where control flow is not allowed.
func (c *checker) constOnly(e ast.Expr) bool {
	if !c.inConst {
		return false
	}
	c.errorf("NEX-E-CONST-001", e.Span(), "control flow is not allowed in a constant expression")
	return true
}

func (c *checker) checkIntLit(e *ast.IntLit, want types.Type, negate bool) types.Type {
	digits, suffix := lexer.SplitNumber(e.Text)
	v, ok := new(big.Int).SetString(digits, 0)
	if !ok {
		return types.Invalid // malformed; reported by the lexer
	}
	if negate {
		v.Neg(v)
	}
	var t types.Type = types.I32
	switch {
	case suffix != "":
		t = types.ByName[suffix]
	case want != nil && types.IsNumeric(want):
		t = want
	}
	if types.IsFloat(t) {
		f, _ := new(big.Float).SetInt(v).Float64()
		c.setValue(e, constant.MakeFloat64(roundFloat(f, t)))
		return t
	}
	if !types.FitsInt(t, v) {
		lo, hi := types.IntRange(t)
		d := c.errorf("NEX-E-TYPE-006", e.Sp, "literal `%s` is out of range for `%s` (%s..=%s)", litText(e.Text, negate), t, lo, hi)
		if suffix == "" && want == nil {
			d.WithHelp(fmt.Sprintf("integer literals default to `i32`; for a wider type, add a suffix such as `%si64`", digits))
			if types.FitsInt(types.I64, v) {
				d.WithFix(diagnostics.Maybe, "make it an `i64` literal", insertAt(e.Sp.End, "i64"))
			}
		}
		return t
	}
	c.setValue(e, constant.Make(v))
	return t
}

func litText(s string, negate bool) string {
	if negate {
		return "-" + s
	}
	return s
}

func (c *checker) checkFloatLit(e *ast.FloatLit, want types.Type, negate bool) types.Type {
	digits, suffix := lexer.SplitNumber(e.Text)
	var t types.Type = types.F64
	if suffix != "" {
		t = types.ByName[suffix]
	} else if want != nil && types.IsFloat(want) {
		t = want
	}
	v := constant.MakeFromLiteral(digits, gotoken.FLOAT, 0)
	if v.Kind() == constant.Unknown {
		return types.Invalid
	}
	f := floatOf(v)
	if negate {
		f = -f
	}
	f = roundFloat(f, t)
	if !types.FitsFloat(t, f) {
		c.errorf("NEX-E-TYPE-006", e.Sp, "literal `%s` is out of range for `%s`", litText(e.Text, negate), t)
		return t
	}
	c.setValue(e, makeFloat(f))
	return t
}

// plannedNames are prelude names that exist in the design but not yet in
// the compiler.
var plannedNames = map[string]string{
	"Ok": "`Result` values", "Err": "`Result` values", "Some": "`Option` values", "None": "`Option` values",
}

func (c *checker) unknownName(id *ast.IdentExpr) {
	if feature, ok := plannedNames[id.Name.Name]; ok {
		c.unsupported(id, feature)
		return
	}
	if c.bodySyntax {
		return // probably declared in code that the parser skipped
	}
	d := c.errorf("NEX-E-NAME-001", id.Sp, "unknown name `%s`", id.Name.Name)
	if s := closest(id.Name.Name, c.visibleNames()); s != "" {
		d.WithHelp(fmt.Sprintf("did you mean `%s`?", s)).
			WithFix(diagnostics.Maybe, fmt.Sprintf("replace with `%s`", s), replace(id.Sp, s))
	}
}

func (c *checker) checkIdent(e *ast.IdentExpr) types.Type {
	sym := c.lookup(e.Name.Name)
	if sym == nil {
		c.unknownName(e)
		return types.Invalid
	}
	c.info.Uses[e.Name] = sym
	switch sym.Kind {
	case SymLocal, SymParam:
		sym.used = true
		return sym.Type
	case SymConst:
		c.evalConst(sym)
		if sym.Value != nil {
			c.setValue(e, sym.Value)
		}
		return sym.Type
	}
	c.unsupported(e, "functions used as values")
	return types.Invalid
}

func (c *checker) checkUnary(e *ast.UnaryExpr, want types.Type) types.Type {
	if e.Op == token.Minus {
		// A negated literal is checked as one literal, so that `-128i8`
		// is in range.
		switch lit := e.X.(type) {
		case *ast.IntLit:
			t := c.checkIntLit(lit, want, true)
			c.record(lit, t)
			if v, ok := c.value(lit); ok {
				c.setValue(e, v)
				// The literal node holds the negated value; give it the
				// positive value so that it stays meaningful on its own.
				if types.IsInteger(t) {
					c.setValue(lit, constant.Make(new(big.Int).Neg(bigOf(v))))
				} else {
					c.setValue(lit, makeFloat(-floatOf(v)))
				}
				if types.IsInteger(t) && !types.IsSigned(t) {
					c.errorf("NEX-E-TYPE-004", e.Sp, "cannot negate a value of unsigned type `%s`", t)
				}
			}
			return t
		case *ast.FloatLit:
			t := c.checkFloatLit(lit, want, true)
			c.record(lit, t)
			if v, ok := c.value(lit); ok {
				c.setValue(lit, makeFloat(-floatOf(v)))
				// Constants cannot represent -0.0, so `-0.0` is negated at
				// run time to keep the sign of zero.
				if floatOf(v) != 0 {
					c.setValue(e, v)
				}
			}
			return t
		}
	}
	if e.Op == token.Star {
		c.unsupported(e, "dereferences (`*`)")
		return types.Invalid
	}
	t := c.checkExpr(e.X, want)
	if t == types.Invalid || t == types.Never {
		return t
	}
	switch e.Op {
	case token.Minus:
		if !(types.IsSigned(t) || types.IsFloat(t)) {
			c.errorf("NEX-E-TYPE-004", e.Sp, "operator `-` cannot be applied to `%s`", t).
				WithHelp("negation requires a signed integer or float type")
			return types.Invalid
		}
	case token.Bang:
		if !(t == types.Bool || types.IsInteger(t)) {
			c.errorf("NEX-E-TYPE-004", e.Sp, "operator `!` cannot be applied to `%s`", t).
				WithHelp("`!` is logical not on `bool` and bitwise not on integers")
			return types.Invalid
		}
	}
	if v, ok := c.value(e.X); ok {
		r, ok, msg := foldUnary(e.Op, v, t)
		if msg != "" {
			c.errorf("NEX-E-CONST-002", e.Sp, "%s", msg)
		} else if ok {
			c.setValue(e, r)
		}
	}
	return t
}

// binaryResult returns the result type of `x op y` where both operands have
// type t, and whether the operator applies to t.
func (c *checker) binaryResult(op token.Kind, t types.Type) (types.Type, bool) {
	switch op {
	case token.Plus, token.Minus, token.Star, token.Slash, token.Percent:
		return t, types.IsNumeric(t)
	case token.PlusPct, token.MinusPct, token.StarPct:
		return t, types.IsInteger(t)
	case token.Amp, token.Pipe, token.Caret:
		return t, types.IsInteger(t) || t == types.Bool
	case token.Shl, token.Shr:
		return t, types.IsInteger(t)
	case token.AndAnd, token.OrOr:
		return types.Bool, t == types.Bool
	case token.Eq, token.NotEq:
		return types.Bool, t == types.Bool || t == types.Char || t == types.Str || types.IsNumeric(t)
	case token.Lt, token.LtEq, token.Gt, token.GtEq:
		return types.Bool, t == types.Char || types.IsNumeric(t)
	}
	return types.Invalid, false
}

func isComparison(op token.Kind) bool {
	switch op {
	case token.Eq, token.NotEq, token.Lt, token.LtEq, token.Gt, token.GtEq:
		return true
	}
	return false
}

// checkOperands checks two operands that must have the same type. An
// untyped literal on the left takes its type from the right operand.
func (c *checker) checkOperands(x, y ast.Expr, want types.Type) (types.Type, types.Type) {
	if isUntypedLiteral(x) && !isUntypedLiteral(y) {
		ty := c.checkExpr(y, want)
		hint := ty
		if ty == types.Never || ty == types.Invalid {
			hint = want
		}
		tx := c.checkExpr(x, hint)
		return tx, ty
	}
	tx := c.checkExpr(x, want)
	hint := tx
	if tx == types.Never || tx == types.Invalid {
		hint = want
	}
	ty := c.checkExpr(y, hint)
	return tx, ty
}

func (c *checker) checkBinary(e *ast.BinaryExpr, want types.Type) types.Type {
	var tx, ty types.Type
	switch {
	case e.Op == token.AndAnd || e.Op == token.OrOr:
		tx, ty = c.checkExpr(e.X, types.Bool), c.checkExpr(e.Y, types.Bool)
	case isComparison(e.Op):
		tx, ty = c.checkOperands(e.X, e.Y, nil)
	default:
		w := want
		if w != nil && !types.IsNumeric(w) && w != types.Bool {
			w = nil
		}
		tx, ty = c.checkOperands(e.X, e.Y, w)
	}
	// Pick the operand type, ignoring operands that never produce a value.
	t := tx
	if t == types.Never {
		t = ty
	}
	if tx == types.Invalid || ty == types.Invalid {
		if r, ok := c.binaryResult(e.Op, t); ok && isComparison(e.Op) {
			return r
		}
		return types.Invalid
	}
	if !types.AssignableTo(ty, t) && !types.AssignableTo(tx, ty) {
		d := c.errorf("NEX-E-TYPE-004", e.OpSpan, "operator `%s` cannot be applied to `%s` and `%s`", e.Op, tx, ty)
		if types.IsNumeric(tx) && types.IsNumeric(ty) {
			d.WithHelp(fmt.Sprintf("NEX never converts implicitly; convert one side with `as`, e.g. `(... as %s)`", tx))
		}
		return types.Invalid
	}
	if t == types.Never {
		return types.Never
	}
	r, ok := c.binaryResult(e.Op, t)
	if !ok {
		d := c.errorf("NEX-E-TYPE-004", e.OpSpan, "operator `%s` cannot be applied to `%s`", e.Op, t)
		switch {
		case t == types.Str && e.Op == token.Plus:
			d.WithHelp("string concatenation is not yet supported; print the parts separately")
		case t == types.Bool && (e.Op == token.Plus || e.Op == token.Minus):
			d.WithHelp("convert with `as`: `(flag as i32)`")
		case e.Op.IsWrapping() && types.IsFloat(t):
			d.WithHelp("wrapping operators apply to integers only; use `" + strings.TrimSuffix(e.Op.String(), "%") + "` for floats")
		}
		return types.Invalid
	}
	vx, okx := c.value(e.X)
	vy, oky := c.value(e.Y)
	if okx && oky {
		v, ok, msg := foldBinary(e.Op, vx, vy, t)
		if msg != "" {
			c.errorf("NEX-E-CONST-002", e.Sp, "%s", msg)
		} else if ok {
			c.setValue(e, v)
		}
	}
	return r
}

func castAllowed(from, to types.Type) bool {
	switch {
	case types.IsNumeric(from) && types.IsNumeric(to):
		return true
	case (from == types.Bool || from == types.Char) && types.IsInteger(to):
		return true
	case from == types.U8 && to == types.Char:
		return true
	}
	return types.Identical(from, to) && from != types.Invalid
}

func (c *checker) checkCast(e *ast.CastExpr) types.Type {
	to := c.resolveType(e.Type)
	from := c.checkExpr(e.X, nil)
	if to == types.Invalid || from == types.Invalid || from == types.Never {
		return to
	}
	if !castAllowed(from, to) {
		d := c.errorf("NEX-E-TYPE-007", e.Sp, "cannot cast `%s` as `%s`", from, to)
		if to == types.Char && types.IsInteger(from) {
			d.WithHelp("only `u8` can be cast to `char`")
		}
		return to
	}
	if v, ok := c.value(e.X); ok {
		if r, ok := foldCast(v, from, to); ok {
			c.setValue(e, r)
		}
	}
	return to
}

func (c *checker) checkCall(e *ast.CallExpr) types.Type {
	if c.inConst {
		c.errorf("NEX-E-CONST-001", e.Sp, "function calls are not allowed in constant expressions")
		return types.Invalid
	}
	id, ok := e.Fun.(*ast.IdentExpr)
	if !ok {
		if _, isField := e.Fun.(*ast.FieldExpr); isField {
			c.unsupported(e.Fun, "method calls and qualified function paths")
			return types.Invalid
		}
		t := c.checkExpr(e.Fun, nil)
		if t != types.Invalid {
			c.errorf("NEX-E-TYPE-003", e.Fun.Span(), "expression of type `%s` is not a function", t)
		}
		return types.Invalid
	}
	sym := c.lookup(id.Name.Name)
	if sym == nil {
		c.unknownName(id)
		for _, a := range e.Args {
			c.checkExpr(a, nil)
		}
		return types.Invalid
	}
	c.info.Uses[id.Name] = sym
	if sym.Kind == SymBuiltin {
		return c.checkBuiltin(e, sym.Builtin)
	}
	ft, isFn := sym.Type.(*types.Func)
	if sym.Kind != SymFunc || !isFn {
		if sym.Kind == SymLocal || sym.Kind == SymParam {
			sym.used = true
		}
		if sym.Type != types.Invalid {
			c.errorf("NEX-E-TYPE-003", id.Sp, "`%s` is a %s of type `%s`, not a function", sym.Name, sym.Kind, sym.Type)
		}
		for _, a := range e.Args {
			c.checkExpr(a, nil)
		}
		return types.Invalid
	}
	c.record(id, ft)
	if len(e.Args) != len(ft.Params) {
		c.errorf("NEX-E-TYPE-002", e.Sp, "function `%s` takes %d argument%s but %d %s given", sym.Name,
			len(ft.Params), plural(len(ft.Params)), len(e.Args), wasWere(len(e.Args))).
			WithNote(c.file, sym.Ident.Sp, "`%s` has type `%s`", sym.Name, ft)
	}
	for i, a := range e.Args {
		if i < len(ft.Params) {
			c.checkExprAs(a, ft.Params[i])
		} else {
			c.checkExpr(a, nil)
		}
	}
	return ft.Result
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func wasWere(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

func (c *checker) checkBuiltin(e *ast.CallExpr, b Builtin) types.Type {
	name := e.Fun.(*ast.IdentExpr).Name.Name
	arity := func(min, max int) bool {
		if len(e.Args) < min || len(e.Args) > max {
			want := fmt.Sprint(min)
			if max != min {
				want = fmt.Sprintf("%d or %d", min, max)
			}
			c.errorf("NEX-E-TYPE-002", e.Sp, "`%s` takes %s argument%s but %d %s given", name, want, plural(max), len(e.Args), wasWere(len(e.Args))).
				WithHelp(BuiltinSignatures[name])
			for _, a := range e.Args {
				c.checkExpr(a, nil)
			}
			return false
		}
		return true
	}
	switch b {
	case BuiltinPrint, BuiltinPrintln:
		min := 1
		if b == BuiltinPrintln {
			min = 0
		}
		if !arity(min, 1) {
			return types.Unit
		}
		if len(e.Args) == 1 {
			t := c.checkExpr(e.Args[0], nil)
			if t != types.Invalid && t != types.Never && !types.IsPrintable(t) {
				c.errorf("NEX-E-TYPE-009", e.Args[0].Span(), "`%s` cannot print a value of type `%s`", name, t).
					WithHelp("printable types: str, bool, char, integers and floats")
			}
		}
		return types.Unit
	case BuiltinPanic:
		if arity(1, 1) {
			c.checkExprAs(e.Args[0], types.Str)
		}
		return types.Never
	case BuiltinAssert:
		if arity(1, 2) {
			c.checkExprAs(e.Args[0], types.Bool)
			if len(e.Args) == 2 {
				c.checkExprAs(e.Args[1], types.Str)
			}
		}
		return types.Unit
	}
	return types.Invalid
}

func (c *checker) checkIf(e *ast.IfExpr, want types.Type) types.Type {
	if c.constOnly(e) {
		return types.Invalid
	}
	c.checkExprAs(e.Cond, types.Bool)
	if e.Else == nil {
		if want != nil && want != types.Unit && want != types.Invalid {
			c.checkBlock(e.Then, nil)
			c.errorf("NEX-E-TYPE-001", e.Sp, "mismatched types: `if` without `else` has type `()`, but `%s` is expected", want).
				WithHelp("add an `else` branch that produces a value")
			return types.Invalid
		} else {
			c.checkBlock(e.Then, types.Unit)
		}
		return types.Unit
	}
	if want != nil {
		tt := c.checkElse(e.Then, want)
		te := c.checkElse(e.Else, want)
		if tt == types.Never && te == types.Never {
			return types.Never
		}
		return want
	}
	if untypedBlock(e.Then) {
		// `if c { 1 } else { x }`: like `1 + x`, the literal takes its type
		// from the other side, so the else branch is checked first.
		te := c.checkElse(e.Else, nil)
		if te == types.Never || te == types.Invalid || !types.IsNumeric(te) {
			tt := c.checkElse(e.Then, nil)
			if te == types.Never {
				return tt
			}
			if te != types.Invalid && !types.AssignableTo(te, tt) {
				c.mismatch(e.Else.Span(), tt, te)
			}
			return tt
		}
		c.checkElse(e.Then, te)
		return te
	}
	tt := c.checkBlock(e.Then, nil)
	if tt == types.Never || tt == types.Invalid {
		return c.checkElse(e.Else, nil)
	}
	// A mismatch in the else branch is reported by checkElse.
	c.checkElse(e.Else, tt)
	return tt
}

// checkElse checks an else branch against want (which may be nil).
func (c *checker) checkElse(e ast.Expr, want types.Type) types.Type {
	if b, ok := e.(*ast.Block); ok {
		t := c.checkBlock(b, want)
		c.record(b, t)
		if want != nil && want != types.Unit && !types.AssignableTo(t, want) {
			if b.Tail != nil {
				return t // mismatch already reported on the tail
			}
			c.mismatch(source.Span{Start: b.Sp.End - 1, End: b.Sp.End}, want, t)
		}
		return t
	}
	return c.checkExpr(e, want)
}

func (c *checker) checkFor(e *ast.ForExpr) types.Type {
	if c.constOnly(e) {
		return types.Invalid
	}
	r, ok := e.Iter.(*ast.RangeExpr)
	if !ok || r.Lo == nil || r.Hi == nil {
		c.unsupported(e.Iter, "`for` loops over values other than integer ranges `a..b` and `a..=b`")
		return types.Unit
	}
	tlo, thi := c.checkOperands(r.Lo, r.Hi, nil)
	t := tlo
	if tlo != types.Invalid && thi != types.Invalid {
		if !types.AssignableTo(thi, tlo) {
			c.errorf("NEX-E-TYPE-004", r.Sp, "range bounds have different types `%s` and `%s`", tlo, thi)
			t = types.Invalid
		} else if !types.IsInteger(tlo) {
			c.errorf("NEX-E-TYPE-004", r.Sp, "range bounds must be integers, found `%s`", tlo)
			t = types.Invalid
		}
	} else {
		t = types.Invalid
	}
	c.record(r, t)
	c.push()
	defer c.pop()
	switch p := e.Pattern.(type) {
	case *ast.BindingPat:
		if p.Mut {
			c.unsupported(p, "`mut` loop variables")
		}
		sym := &Symbol{Kind: SymLocal, Name: p.Name.Name, Ident: p.Name, Type: t}
		c.declareLocal(sym)
		c.info.Locals[e] = sym
	case *ast.WildcardPat:
	default:
		c.unsupported(e.Pattern, "destructuring patterns in `for` loops")
	}
	c.loops = append(c.loops, &loopCtx{})
	c.checkBlock(e.Body, types.Unit)
	c.loops = c.loops[:len(c.loops)-1]
	return types.Unit
}

// mainStub is the text appended to a file to give it a main function.
func mainStub(content []byte) string {
	if len(content) > 0 && content[len(content)-1] != '\n' {
		return "\n\nfn main() {\n}\n"
	}
	return "\nfn main() {\n}\n"
}

// untypedBlock reports whether a block is just an unsuffixed numeric
// literal, such as `{ 1 }` or `{ -2.5 }`, whose type comes from context.
func untypedBlock(b *ast.Block) bool {
	return len(b.Stmts) == 0 && b.Tail != nil && untypedLit(b.Tail)
}

func untypedLit(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.IntLit:
		_, suffix := lexer.SplitNumber(e.Text)
		return suffix == ""
	case *ast.FloatLit:
		_, suffix := lexer.SplitNumber(e.Text)
		return suffix == ""
	case *ast.ParenExpr:
		return untypedLit(e.X)
	case *ast.UnaryExpr:
		return e.Op == token.Minus && untypedLit(e.X)
	}
	return false
}
