// Package format prints NEX source in its one canonical layout.
//
// The formatter works from the syntax tree and re-inserts every comment
// from the lexer. It never changes what a program means: before returning,
// it parses its own output and checks that the syntax tree and the
// comments are the same as in the input. If they are not, it returns an
// error instead of the output.
//
// Layout rules:
//   - four spaces of indentation; `{` on the same line as its construct;
//   - one statement, field, variant or match arm per line;
//   - single spaces around binary operators, after `,` and `:`, none
//     inside brackets;
//   - a block that was written on one line with at most one statement and
//     no comments stays on one line;
//   - runs of blank lines become one blank line; top-level functions and
//     types are separated by one blank line;
//   - `;` is kept only where it changes meaning (after the last expression
//     of a block, where it discards the block's value).
package format

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/lexer"
	"github.com/AmpedWasTaken/NEX/compiler/parser"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
)

// SyntaxError is returned for input that does not parse. Files with syntax
// errors are never formatted.
type SyntaxError struct {
	Diagnostics []*diagnostics.Diagnostic
}

func (e *SyntaxError) Error() string {
	d := e.Diagnostics[0]
	if d.File != nil {
		p := d.File.Position(d.Span.Start)
		return fmt.Sprintf("%s:%d:%d: %s (%s); fix syntax errors before formatting", d.File.Name, p.Line, p.Column, d.Message, d.Code)
	}
	return d.Message
}

// Source formats a NEX source file.
func Source(name string, src []byte) ([]byte, error) {
	file := source.NewFile(name, src)
	diags := &diagnostics.Bag{}
	lx := lexer.Lex(file, diags)
	f := parser.Parse(file, lx, diags)
	if diags.HasErrors() {
		var errs []*diagnostics.Diagnostic
		for _, d := range diags.All() {
			if d.Severity == diagnostics.Error {
				errs = append(errs, d)
			}
		}
		return nil, &SyntaxError{Diagnostics: errs}
	}
	p := &printer{src: file.Content, comments: lx.Comments, atLineStart: true}
	p.file(f)
	out := p.buf.Bytes()
	if err := verify(file, f, lx.Comments, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Verification

func verify(orig *source.File, f *ast.File, comments []token.Comment, out []byte) error {
	nf := source.NewFile(orig.Name, out)
	d := &diagnostics.Bag{}
	lx := lexer.Lex(nf, d)
	g := parser.Parse(nf, lx, d)
	if d.HasErrors() {
		return fmt.Errorf("internal formatter error: the output does not parse (%s); please report this", d.All()[0].Message)
	}
	if shape(orig, f) != shape(nf, g) {
		return errors.New("internal formatter error: the output would change the program; please report this")
	}
	if len(lx.Comments) != len(comments) {
		return errors.New("internal formatter error: a comment would be lost; please report this")
	}
	for i := range comments {
		if commentText(comments[i]) != commentText(lx.Comments[i]) {
			return errors.New("internal formatter error: a comment would change; please report this")
		}
	}
	return nil
}

// shape returns the syntax tree as JSON without source positions.
func shape(file *source.File, f *ast.File) string {
	data, _ := json.Marshal(ast.ToJSON(file, f))
	var v any
	_ = json.Unmarshal(data, &v)
	stripSpans(v)
	data, _ = json.Marshal(v)
	return string(data)
}

func stripSpans(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if k == "span" || strings.HasSuffix(k, "_span") {
				delete(x, k)
				continue
			}
			stripSpans(e)
		}
	case []any:
		for _, e := range x {
			stripSpans(e)
		}
	}
}

func commentText(c token.Comment) string { return strings.TrimRight(c.Text, " \t\r") }

// ---------------------------------------------------------------------------
// Printer

type printer struct {
	src         []byte
	comments    []token.Comment
	ci          int // next comment to print
	buf         bytes.Buffer
	indent      int
	atLineStart bool
}

func (p *printer) w(s string) {
	if s == "" {
		return
	}
	if p.atLineStart {
		p.buf.WriteString(strings.Repeat("    ", p.indent))
		p.atLineStart = false
	}
	p.buf.WriteString(s)
}

func (p *printer) nl() {
	p.buf.WriteByte('\n')
	p.atLineStart = true
}

// blank reports whether the source has a blank line between a and b.
func (p *printer) blank(a, b int) bool {
	if a < 0 {
		a = 0
	}
	if b > len(p.src) {
		b = len(p.src)
	}
	return a < b && bytes.Count(p.src[a:b], []byte("\n")) >= 2
}

// multiline reports whether the source text in sp spans several lines.
func (p *printer) multiline(sp source.Span) bool {
	return sp.Start < sp.End && sp.End <= len(p.src) && bytes.ContainsRune(p.src[sp.Start:sp.End], '\n')
}

// commentsIn reports whether a comment starts in [a, b).
func (p *printer) commentsIn(a, b int) bool {
	for i := p.ci; i < len(p.comments); i++ {
		s := p.comments[i].Span.Start
		if s >= b {
			return false
		}
		if s >= a {
			return true
		}
	}
	return false
}

// trailing prints a comment that starts on the same source line after end.
// It returns the end of what was consumed.
func (p *printer) trailing(end int) int {
	if p.ci >= len(p.comments) {
		return end
	}
	c := p.comments[p.ci]
	if c.Span.Start < end || bytes.ContainsRune(p.src[end:c.Span.Start], '\n') {
		return end
	}
	p.w(" " + commentText(c))
	p.ci++
	return c.Span.End
}

type item struct {
	start, end int
	print      func()
}

// lines prints items one per line. open is the source offset where the
// enclosing construct's content starts, close where it ends; comments
// before close are printed. forceBlank, if not nil, says whether a blank
// line must separate two items.
func (p *printer) lines(items []item, open, close int, forceBlank func(i int) bool) {
	prevEnd := open
	printed := false // whether this list has printed anything yet
	comment := func(blankOK bool) {
		c := p.comments[p.ci]
		if blankOK && printed && p.blank(prevEnd, c.Span.Start) {
			p.nl()
		}
		p.w(commentText(c))
		p.nl()
		prevEnd, printed = c.Span.End, true
		p.ci++
	}
	pending := func(limit int) bool {
		return p.ci < len(p.comments) && p.comments[p.ci].Span.Start < limit
	}
	for i, it := range items {
		// The item and the comments right before it form a group; the
		// blank line, if any, goes before the group.
		groupStart := it.start
		if pending(it.start) {
			groupStart = p.comments[p.ci].Span.Start
		}
		if printed && ((forceBlank != nil && i > 0 && forceBlank(i)) || p.blank(prevEnd, groupStart)) {
			p.nl()
		}
		if pending(it.start) {
			comment(false)
			for pending(it.start) {
				comment(true)
			}
			// Keep a blank line between comments and the item: it decides
			// whether a `///` comment documents the item.
			if p.blank(prevEnd, it.start) {
				p.nl()
			}
		}
		it.print()
		prevEnd = p.trailing(it.end)
		p.nl()
		printed = true
	}
	for pending(close) {
		comment(true)
	}
}

// ---------------------------------------------------------------------------
// Declarations

func (p *printer) file(f *ast.File) {
	var items []item
	var kinds []ast.Node
	if f.Module != nil {
		m := f.Module
		items = append(items, item{m.Sp.Start, m.Sp.End, func() { p.w("module " + path(m.Path)) }})
		kinds = append(kinds, m)
	}
	for _, d := range f.Decls {
		d := d
		items = append(items, item{d.Span().Start, d.Span().End, func() { p.decl(d) }})
		kinds = append(kinds, d)
	}
	p.lines(items, 0, len(p.src)+1, func(i int) bool {
		return !compact(kinds[i-1]) || !compact(kinds[i])
	})
}

// compact declarations may sit on consecutive lines.
func compact(n ast.Node) bool {
	switch n.(type) {
	case *ast.ConstDecl, *ast.UseDecl:
		return true
	}
	return false
}

func (p *printer) decl(d ast.Decl) {
	switch d := d.(type) {
	case *ast.FnDecl:
		p.fn(d)
	case *ast.ConstDecl:
		p.pub(d.Pub)
		p.w("const " + d.Name.Name)
		if d.Type != nil {
			p.w(": ")
			p.typ(d.Type)
		}
		p.w(" = ")
		p.expr(d.Value)
	case *ast.UseDecl:
		p.pub(d.Pub)
		p.w("use " + path(d.Path))
		if d.Alias != nil {
			p.w(" as " + d.Alias.Name)
		}
	case *ast.TypeDecl:
		p.pub(d.Pub)
		p.w("type " + d.Name.Name)
		p.generics(d.Generics)
		p.w(" = ")
		p.typ(d.Type)
	case *ast.EnumDecl:
		p.pub(d.Pub)
		p.w("enum " + d.Name.Name)
		p.generics(d.Generics)
		p.w(" ")
		var items []item
		for _, v := range d.Variants {
			v := v
			items = append(items, item{v.Sp.Start, v.Sp.End, func() { p.variant(v) }})
		}
		p.braced(items, d.Sp, nil)
	case *ast.TraitDecl:
		p.pub(d.Pub)
		p.w("trait " + d.Name.Name)
		p.generics(d.Generics)
		p.w(" ")
		p.methods(d.Methods, d.Sp)
	case *ast.ImplDecl:
		p.w("impl")
		p.generics(d.Generics)
		p.w(" ")
		if d.Trait != nil {
			p.typ(d.Trait)
			p.w(" for ")
		}
		p.typ(d.Type)
		p.w(" ")
		p.methods(d.Methods, d.Sp)
	case *ast.ModuleDecl:
		p.w("module " + path(d.Path))
	default:
		panic(fmt.Sprintf("format: unexpected declaration %T", d))
	}
}

func (p *printer) pub(b bool) {
	if b {
		p.w("pub ")
	}
}

func (p *printer) methods(ms []*ast.FnDecl, outer source.Span) {
	var items []item
	for _, m := range ms {
		m := m
		items = append(items, item{m.Sp.Start, m.Sp.End, func() { p.fn(m) }})
	}
	p.braced(items, outer, func(i int) bool { return ms[i-1].Body != nil || ms[i].Body != nil })
}

// braced prints `{`, the items one per line, and `}`. outer is the span of
// the construct, whose last byte is the closing brace.
func (p *printer) braced(items []item, outer source.Span, forceBlank func(int) bool) {
	open := braceAfter(p.src, outer, items)
	close := outer.End - 1
	if len(items) == 0 && !p.commentsIn(open, close) {
		p.w("{}")
		return
	}
	p.w("{")
	p.trailing(open)
	p.nl()
	p.indent++
	p.lines(items, open, close, forceBlank)
	p.indent--
	p.w("}")
}

// braceAfter finds the offset just after the `{` that opens a braced list
// inside outer: the last `{` before the first item, or before the closing
// brace when there are no items.
func braceAfter(src []byte, outer source.Span, items []item) int {
	limit := outer.End - 1
	if len(items) > 0 {
		limit = items[0].start
	}
	if i := bytes.LastIndexByte(src[outer.Start:limit], '{'); i >= 0 {
		return outer.Start + i + 1
	}
	return limit
}

func (p *printer) fn(d *ast.FnDecl) {
	p.pub(d.Pub)
	if d.Unsafe {
		p.w("unsafe ")
	}
	p.w("fn " + d.Name.Name)
	p.generics(d.Generics)
	p.w("(")
	first := true
	sep := func() {
		if !first {
			p.w(", ")
		}
		first = false
	}
	switch d.Self {
	case ast.SelfValue:
		sep()
		p.w("self")
	case ast.SelfMutVal:
		sep()
		p.w("mut self")
	case ast.SelfRef:
		sep()
		p.w("&self")
	case ast.SelfMutRef:
		sep()
		p.w("&mut self")
	}
	for _, prm := range d.Params {
		sep()
		if prm.Mut {
			p.w("mut ")
		}
		p.w(prm.Name.Name + ": ")
		p.typ(prm.Type)
	}
	p.w(")")
	if d.Result != nil {
		p.w(" -> ")
		p.typ(d.Result)
	}
	if d.Body != nil {
		p.w(" ")
		p.block(d.Body)
	}
}

func (p *printer) generics(gs []*ast.GenericParam) {
	if len(gs) == 0 {
		return
	}
	p.w("<")
	for i, g := range gs {
		if i > 0 {
			p.w(", ")
		}
		p.w(g.Name.Name)
		for j, b := range g.Bounds {
			if j == 0 {
				p.w(": ")
			} else {
				p.w(" + ")
			}
			p.typ(b)
		}
	}
	p.w(">")
}

func (p *printer) variant(v *ast.Variant) {
	p.w(v.Name.Name)
	switch {
	case v.Struct:
		p.w(" ")
		p.inlineFields(v.Fields)
	case v.Tuple != nil:
		p.w("(")
		for i, t := range v.Tuple {
			if i > 0 {
				p.w(", ")
			}
			p.typ(t)
		}
		p.w(")")
	}
}

func (p *printer) inlineFields(fs []*ast.Field) {
	if len(fs) == 0 {
		p.w("{}")
		return
	}
	p.w("{ ")
	for i, f := range fs {
		if i > 0 {
			p.w(", ")
		}
		p.field(f)
	}
	p.w(" }")
}

func (p *printer) field(f *ast.Field) {
	p.pub(f.Pub)
	p.w(f.Name.Name + ": ")
	p.typ(f.Type)
}

// ---------------------------------------------------------------------------
// Types

func path(ids []*ast.Ident) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = id.Name
	}
	return strings.Join(parts, ".")
}

func (p *printer) typ(t ast.TypeExpr) {
	switch t := t.(type) {
	case *ast.NamedType:
		p.w(path(t.Path))
		if len(t.Args) > 0 {
			p.w("<")
			for i, a := range t.Args {
				if i > 0 {
					p.w(", ")
				}
				p.typ(a)
			}
			p.w(">")
		}
	case *ast.SelfType:
		p.w("Self")
	case *ast.RefType:
		p.w("&")
		if t.Mut {
			p.w("mut ")
		}
		p.typ(t.Elem)
	case *ast.ArrayType:
		p.w("[")
		p.typ(t.Elem)
		p.w("; ")
		p.expr(t.Len)
		p.w("]")
	case *ast.SliceType:
		p.w("[")
		p.typ(t.Elem)
		p.w("]")
	case *ast.TupleType:
		p.w("(")
		for i, e := range t.Elems {
			if i > 0 {
				p.w(", ")
			}
			p.typ(e)
		}
		if len(t.Elems) == 1 {
			p.w(",")
		}
		p.w(")")
	case *ast.FnType:
		p.w("fn(")
		for i, e := range t.Params {
			if i > 0 {
				p.w(", ")
			}
			p.typ(e)
		}
		p.w(")")
		if t.Result != nil {
			p.w(" -> ")
			p.typ(t.Result)
		}
	case *ast.StructType:
		var items []item
		for _, f := range t.Fields {
			f := f
			items = append(items, item{f.Sp.Start, f.Sp.End, func() { p.field(f) }})
		}
		p.braced(items, t.Sp, nil)
	default:
		panic(fmt.Sprintf("format: unexpected type %T", t))
	}
}

// ---------------------------------------------------------------------------
// Statements and blocks

func (p *printer) block(b *ast.Block) {
	var items []item
	for i, s := range b.Stmts {
		s := s
		last := i == len(b.Stmts)-1 && b.Tail == nil
		items = append(items, item{s.Span().Start, s.Span().End, func() { p.stmt(s, last) }})
	}
	if b.Tail != nil {
		items = append(items, item{b.Tail.Span().Start, b.Tail.Span().End, func() { p.expr(b.Tail) }})
	}
	open, close := b.Sp.Start+1, b.Sp.End-1
	if len(items) == 0 && !p.commentsIn(open, close) {
		p.w("{}")
		return
	}
	if len(items) == 1 && !p.multiline(b.Sp) && !p.commentsIn(open, close) {
		p.w("{ ")
		items[0].print()
		p.w(" }")
		return
	}
	p.w("{")
	p.trailing(open)
	p.nl()
	p.indent++
	p.lines(items, open, close, nil)
	p.indent--
	p.w("}")
}

// stmt prints a statement. last is true for the final statement of a block
// without a tail expression, where an explicit `;` must be kept: without
// it the expression would become the block's value.
func (p *printer) stmt(s ast.Stmt, last bool) {
	switch s := s.(type) {
	case *ast.LetStmt:
		p.w("let ")
		if s.Mut {
			p.w("mut ")
		}
		p.w(s.Name.Name)
		if s.Type != nil {
			p.w(": ")
			p.typ(s.Type)
		}
		if s.Value != nil {
			p.w(" = ")
			p.expr(s.Value)
		}
	case *ast.AssignStmt:
		p.expr(s.Target)
		p.w(" " + s.Op.String() + " ")
		p.expr(s.Value)
	case *ast.ExprStmt:
		p.expr(s.X)
		if s.Semi && last {
			p.w(";")
		}
	default:
		panic(fmt.Sprintf("format: unexpected statement %T", s))
	}
}

// ---------------------------------------------------------------------------
// Expressions

func (p *printer) exprList(es []ast.Expr) {
	for i, e := range es {
		if i > 0 {
			p.w(", ")
		}
		p.expr(e)
	}
}

func (p *printer) expr(e ast.Expr) {
	switch e := e.(type) {
	case *ast.IdentExpr:
		p.w(e.Name.Name)
	case *ast.IntLit:
		p.w(e.Text)
	case *ast.FloatLit:
		p.w(e.Text)
	case *ast.StringLit:
		p.w(e.Text)
	case *ast.CharLit:
		p.w(e.Text)
	case *ast.BoolLit:
		if e.Value {
			p.w("true")
		} else {
			p.w("false")
		}
	case *ast.UnitLit:
		p.w("()")
	case *ast.SelfExpr:
		p.w("self")
	case *ast.ParenExpr:
		p.w("(")
		p.expr(e.X)
		p.w(")")
	case *ast.TupleExpr:
		p.w("(")
		p.exprList(e.Elems)
		if len(e.Elems) == 1 {
			p.w(",")
		}
		p.w(")")
	case *ast.UnaryExpr:
		p.w(e.Op.String())
		p.expr(e.X)
	case *ast.RefExpr:
		p.w("&")
		if e.Mut {
			p.w("mut ")
		}
		p.expr(e.X)
	case *ast.BinaryExpr:
		p.expr(e.X)
		p.w(" " + e.Op.String() + " ")
		p.expr(e.Y)
	case *ast.CastExpr:
		p.expr(e.X)
		p.w(" as ")
		p.typ(e.Type)
	case *ast.RangeExpr:
		if e.Lo != nil {
			p.expr(e.Lo)
		}
		if e.Inclusive {
			p.w("..=")
		} else {
			p.w("..")
		}
		if e.Hi != nil {
			p.expr(e.Hi)
		}
	case *ast.CallExpr:
		p.expr(e.Fun)
		p.w("(")
		p.exprList(e.Args)
		p.w(")")
	case *ast.FieldExpr:
		p.expr(e.X)
		p.w("." + e.Name.Name)
	case *ast.IndexExpr:
		p.expr(e.X)
		p.w("[")
		p.expr(e.Index)
		p.w("]")
	case *ast.TryExpr:
		p.expr(e.X)
		p.w("?")
	case *ast.StructLit:
		p.structLit(e)
	case *ast.ArrayLit:
		p.w("[")
		p.exprList(e.Elems)
		p.w("]")
	case *ast.Block:
		p.block(e)
	case *ast.IfExpr:
		p.w("if ")
		p.expr(e.Cond)
		p.w(" ")
		p.block(e.Then)
		if e.Else != nil {
			p.w(" else ")
			p.expr(e.Else)
		}
	case *ast.WhileExpr:
		p.w("while ")
		p.expr(e.Cond)
		p.w(" ")
		p.block(e.Body)
	case *ast.LoopExpr:
		p.w("loop ")
		p.block(e.Body)
	case *ast.ForExpr:
		p.w("for ")
		p.pattern(e.Pattern)
		p.w(" in ")
		p.expr(e.Iter)
		p.w(" ")
		p.block(e.Body)
	case *ast.MatchExpr:
		p.w("match ")
		p.expr(e.X)
		p.w(" ")
		var items []item
		for _, a := range e.Arms {
			a := a
			items = append(items, item{a.Sp.Start, a.Sp.End, func() {
				p.pattern(a.Pattern)
				if a.Guard != nil {
					p.w(" if ")
					p.expr(a.Guard)
				}
				p.w(" => ")
				p.expr(a.Body)
			}})
		}
		p.braced(items, e.Sp, nil)
	case *ast.ClosureExpr:
		if len(e.Params) == 0 {
			p.w("||")
		} else {
			p.w("|")
			for i, cp := range e.Params {
				if i > 0 {
					p.w(", ")
				}
				p.w(cp.Name.Name)
				if cp.Type != nil {
					p.w(": ")
					p.typ(cp.Type)
				}
			}
			p.w("|")
		}
		if e.Result != nil {
			p.w(" -> ")
			p.typ(e.Result)
		}
		p.w(" ")
		p.expr(e.Body)
	case *ast.ReturnExpr:
		p.w("return")
		if e.X != nil {
			p.w(" ")
			p.expr(e.X)
		}
	case *ast.BreakExpr:
		p.w("break")
		if e.X != nil {
			p.w(" ")
			p.expr(e.X)
		}
	case *ast.ContinueExpr:
		p.w("continue")
	case *ast.UnsafeExpr:
		p.w("unsafe ")
		p.block(e.Body)
	default:
		panic(fmt.Sprintf("format: unexpected expression %T", e))
	}
}

func (p *printer) structLit(e *ast.StructLit) {
	p.expr(e.Type)
	p.w(" ")
	printField := func(f *ast.FieldInit) {
		p.w(f.Name.Name)
		if f.Value != nil {
			p.w(": ")
			p.expr(f.Value)
		}
	}
	open := e.Type.Span().End
	if !p.multiline(e.Sp) && !p.commentsIn(open, e.Sp.End) {
		if len(e.Fields) == 0 {
			p.w("{}")
			return
		}
		p.w("{ ")
		for i, f := range e.Fields {
			if i > 0 {
				p.w(", ")
			}
			printField(f)
		}
		p.w(" }")
		return
	}
	var items []item
	for _, f := range e.Fields {
		f := f
		items = append(items, item{f.Sp.Start, f.Sp.End, func() { printField(f) }})
	}
	p.braced(items, source.Span{Start: open, End: e.Sp.End}, nil)
}

// ---------------------------------------------------------------------------
// Patterns

func (p *printer) pattern(pt ast.Pattern) {
	switch pt := pt.(type) {
	case *ast.WildcardPat:
		p.w("_")
	case *ast.BindingPat:
		if pt.Mut {
			p.w("mut ")
		}
		p.w(pt.Name.Name)
	case *ast.LiteralPat:
		p.expr(pt.Value)
	case *ast.RangePat:
		p.expr(pt.Lo)
		if pt.Inclusive {
			p.w("..=")
		} else {
			p.w("..")
		}
		p.expr(pt.Hi)
	case *ast.VariantPat:
		p.w(path(pt.Path))
		if pt.HasArgs {
			p.w("(")
			for i, a := range pt.Args {
				if i > 0 {
					p.w(", ")
				}
				p.pattern(a)
			}
			p.w(")")
		}
	case *ast.StructPat:
		p.w(path(pt.Path) + " {")
		parts := 0
		for _, f := range pt.Fields {
			if parts > 0 {
				p.w(",")
			}
			p.w(" " + f.Name.Name)
			if f.Pattern != nil {
				p.w(": ")
				p.pattern(f.Pattern)
			}
			parts++
		}
		if pt.Rest {
			if parts > 0 {
				p.w(",")
			}
			p.w(" ..")
			parts++
		}
		if parts > 0 {
			p.w(" ")
		}
		p.w("}")
	case *ast.TuplePat:
		p.w("(")
		for i, e := range pt.Elems {
			if i > 0 {
				p.w(", ")
			}
			p.pattern(e)
		}
		if len(pt.Elems) == 1 {
			p.w(",")
		}
		p.w(")")
	case *ast.OrPat:
		for i, a := range pt.Alts {
			if i > 0 {
				p.w(" | ")
			}
			p.pattern(a)
		}
	default:
		panic(fmt.Sprintf("format: unexpected pattern %T", pt))
	}
}
