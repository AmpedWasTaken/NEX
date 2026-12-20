// Package parser builds an AST from NEX tokens.
//
// The parser is hand-written recursive descent, with precedence climbing for
// binary operators. It recovers from errors at statement and declaration
// boundaries, so one syntax error does not hide later ones. The grammar it
// implements is docs/specification/grammar.ebnf.
package parser

import (
	"fmt"
	"strings"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/lexer"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
)

// maxErrors bounds the syntax errors reported for one file.
const maxErrors = 50

type parser struct {
	file     *source.File
	toks     []token.Token
	pos      int
	diags    *diagnostics.Bag
	comments []token.Comment
	lastErr  int // token index of the last error, to suppress cascades
	errs     int
}

// ParseFile lexes and parses a file. It always returns a File, possibly
// containing Bad nodes where errors occurred.
func ParseFile(file *source.File, diags *diagnostics.Bag) *ast.File {
	lx := lexer.Lex(file, diags)
	return Parse(file, lx, diags)
}

// Parse parses the tokens of a lexed file.
func Parse(file *source.File, lx lexer.Result, diags *diagnostics.Bag) *ast.File {
	p := &parser{file: file, toks: lx.Tokens, diags: diags, comments: lx.Comments, lastErr: -1}
	return p.parseFile()
}

// ---------------------------------------------------------------------------
// Token helpers

func (p *parser) tok() token.Token { return p.toks[p.pos] }

func (p *parser) peek(n int) token.Token {
	if p.pos+n < len(p.toks) {
		return p.toks[p.pos+n]
	}
	return p.toks[len(p.toks)-1]
}

func (p *parser) at(k token.Kind) bool { return p.toks[p.pos].Kind == k }

func (p *parser) next() token.Token {
	t := p.toks[p.pos]
	if t.Kind != token.EOF {
		p.pos++
	}
	return t
}

func (p *parser) accept(k token.Kind) bool {
	if p.at(k) {
		p.next()
		return true
	}
	return false
}

// prevEnd is the end offset of the last consumed token.
func (p *parser) prevEnd() int {
	if p.pos == 0 {
		return 0
	}
	return p.toks[p.pos-1].Span.End
}

func (p *parser) span(start int) source.Span { return source.Span{Start: start, End: p.prevEnd()} }

func (p *parser) skipNewlines() {
	for p.at(token.Newline) {
		p.next()
	}
}

func describe(t token.Token) string {
	switch t.Kind {
	case token.Ident:
		return fmt.Sprintf("identifier `%s`", t.Text)
	case token.Int, token.Float, token.String, token.Char:
		return fmt.Sprintf("%s `%s`", t.Kind, t.Text)
	case token.EOF, token.Newline:
		return t.Kind.String()
	case token.Invalid:
		return fmt.Sprintf("`%s`", t.Text)
	}
	if t.Kind.IsKeyword() {
		return fmt.Sprintf("keyword `%s`", t.Kind)
	}
	return fmt.Sprintf("`%s`", t.Kind)
}

func (p *parser) errorAt(code string, sp source.Span, format string, args ...any) *diagnostics.Diagnostic {
	if p.lastErr == p.pos || p.errs >= maxErrors {
		return &diagnostics.Diagnostic{} // suppressed; returned so callers can chain
	}
	p.lastErr = p.pos
	p.errs++
	return p.diags.Report(code, p.file, sp, format, args...)
}

// unexpected reports the current token as unexpected.
func (p *parser) unexpected(expected string) *diagnostics.Diagnostic {
	t := p.tok()
	if t.Kind == token.Invalid {
		// The lexer already reported this character.
		p.lastErr = p.pos
		return &diagnostics.Diagnostic{}
	}
	d := p.errorAt("NEX-E-PARSE-001", t.Span, "expected %s, found %s", expected, describe(t))
	if t.Kind.IsReserved() {
		d.WithHelp(fmt.Sprintf("`%s` is reserved for a planned feature and cannot be used yet", t.Kind))
	}
	return d
}

func (p *parser) expect(k token.Kind, what string) token.Token {
	if p.at(k) {
		return p.next()
	}
	if what == "" {
		what = "`" + k.String() + "`"
	}
	p.unexpected(what)
	return token.Token{Kind: token.Invalid, Span: source.Span{Start: p.tok().Span.Start, End: p.tok().Span.Start}}
}

func (p *parser) ident(what string) *ast.Ident {
	t := p.tok()
	if t.Kind == token.Ident {
		p.next()
		return &ast.Ident{Base: ast.Base{Sp: t.Span}, Name: t.Text}
	}
	p.unexpected(what)
	return &ast.Ident{Base: ast.Base{Sp: source.Span{Start: t.Span.Start, End: t.Span.Start}}, Name: "_"}
}

// expectGt consumes a `>` closing a generic list, splitting `>>`, `>=` and
// `>>=` tokens when needed.
func (p *parser) expectGt() {
	t := p.tok()
	rest := map[token.Kind]token.Kind{token.Shr: token.Gt, token.GtEq: token.Assign, token.ShrEq: token.GtEq}
	if t.Kind == token.Gt {
		p.next()
		return
	}
	if r, ok := rest[t.Kind]; ok {
		p.toks[p.pos] = token.Token{Kind: r, Text: t.Text[1:], Span: source.Span{Start: t.Span.Start + 1, End: t.Span.End}}
		return
	}
	p.unexpected("`>`")
}

// sync skips tokens until a statement boundary: a Newline or `;` outside
// nested brackets, or an unmatched `}`. It does not consume the `}`.
func (p *parser) sync() {
	depth := 0
	for !p.at(token.EOF) {
		switch p.tok().Kind {
		case token.LParen, token.LBracket, token.LBrace:
			depth++
		case token.RParen, token.RBracket:
			if depth > 0 {
				depth--
			}
		case token.RBrace:
			if depth == 0 {
				return
			}
			depth--
		case token.Newline, token.Semicolon:
			if depth == 0 {
				p.next()
				return
			}
		}
		p.next()
	}
}

// syncDecl skips to the start of the next top-level declaration.
func (p *parser) syncDecl() {
	depth := 0
	for !p.at(token.EOF) {
		k := p.tok().Kind
		switch k {
		case token.LParen, token.LBracket, token.LBrace:
			depth++
		case token.RParen, token.RBracket, token.RBrace:
			if depth > 0 {
				depth--
			}
		}
		p.next()
		if depth == 0 && (k == token.Newline || k == token.Semicolon || k == token.RBrace) {
			if isDeclStart(p.tok().Kind) || p.at(token.EOF) {
				return
			}
		}
	}
}

func isDeclStart(k token.Kind) bool {
	switch k {
	case token.KwFn, token.KwType, token.KwEnum, token.KwTrait, token.KwImpl,
		token.KwConst, token.KwUse, token.KwModule, token.KwPub, token.KwUnsafe:
		return true
	}
	return false
}

// docFor returns the `///` comment block that ends on the line directly
// above offset start.
func (p *parser) docFor(start int) string {
	var lines []string
	cur := start
	for i := len(p.comments) - 1; i >= 0; i-- {
		c := p.comments[i]
		if c.Span.End > cur {
			continue
		}
		gap := string(p.file.Content[c.Span.End:cur])
		if strings.TrimSpace(gap) != "" || strings.Count(gap, "\n") > 1 || !c.Doc {
			break
		}
		text := strings.TrimPrefix(c.Text, "///")
		text = strings.TrimPrefix(text, " ")
		lines = append([]string{text}, lines...)
		cur = c.Span.Start
	}
	return strings.Join(lines, "\n")
}

// ---------------------------------------------------------------------------
// Declarations

func (p *parser) parseFile() *ast.File {
	f := &ast.File{}
	p.skipTerms()
	for !p.at(token.EOF) {
		before := p.pos
		var d ast.Decl
		if p.at(token.KwModule) {
			m := p.parseModule()
			if f.Module == nil && len(f.Decls) == 0 {
				f.Module = m
			} else {
				p.diags.Report("NEX-E-PARSE-005", p.file, m.Sp, "module declaration must be the first item in the file").
					WithHelp("move `module` to the top of the file; a file has at most one")
			}
		} else {
			d = p.parseDecl()
			if d != nil {
				f.Decls = append(f.Decls, d)
			}
		}
		if _, bad := d.(*ast.BadDecl); bad {
			p.syncDecl()
		} else if !p.at(token.EOF) && !p.at(token.Newline) && !p.at(token.Semicolon) {
			p.errorAt("NEX-E-PARSE-002", p.tok().Span, "expected newline after declaration, found %s", describe(p.tok()))
			p.syncDecl()
		}
		if p.pos == before {
			p.next() // guarantee progress
		}
		p.skipTerms()
	}
	f.Sp = source.Span{Start: 0, End: len(p.file.Content)}
	return f
}

func (p *parser) skipTerms() {
	for p.at(token.Newline) || p.at(token.Semicolon) {
		p.next()
	}
}

func (p *parser) parseModule() *ast.ModuleDecl {
	start := p.next().Span.Start
	m := &ast.ModuleDecl{Path: p.parsePath()}
	m.Sp = p.span(start)
	return m
}

func (p *parser) parsePath() []*ast.Ident {
	path := []*ast.Ident{p.ident("identifier")}
	for p.at(token.Dot) && p.peek(1).Kind == token.Ident {
		p.next()
		path = append(path, p.ident("identifier"))
	}
	return path
}

func (p *parser) parseDecl() ast.Decl {
	start := p.tok().Span.Start
	doc := p.docFor(start)
	pub := p.accept(token.KwPub)
	switch p.tok().Kind {
	case token.KwFn:
		return p.parseFn(start, doc, pub, false, true)
	case token.KwUnsafe:
		if p.peek(1).Kind == token.KwFn {
			p.next()
			return p.parseFn(start, doc, pub, true, true)
		}
	case token.KwType:
		return p.parseTypeDecl(start, doc, pub)
	case token.KwEnum:
		return p.parseEnum(start, doc, pub)
	case token.KwTrait:
		return p.parseTrait(start, doc, pub)
	case token.KwImpl:
		if pub {
			p.errorAt("NEX-E-PARSE-001", p.tok().Span, "`impl` blocks cannot be `pub`; mark the methods `pub` instead")
		}
		return p.parseImpl(start)
	case token.KwConst:
		return p.parseConst(start, doc, pub)
	case token.KwUse:
		return p.parseUse(start, pub)
	}
	p.unexpected("a declaration (`fn`, `type`, `enum`, `trait`, `impl`, `const` or `use`)")
	return &ast.BadDecl{Base: ast.Base{Sp: p.tok().Span}}
}

func (p *parser) parseGenerics() []*ast.GenericParam {
	if !p.at(token.Lt) {
		return nil
	}
	p.next()
	var out []*ast.GenericParam
	for !p.at(token.Gt) && !p.at(token.EOF) {
		start := p.tok().Span.Start
		g := &ast.GenericParam{Name: p.ident("type parameter name")}
		if p.accept(token.Colon) {
			g.Bounds = append(g.Bounds, p.parseType())
			for p.accept(token.Plus) {
				g.Bounds = append(g.Bounds, p.parseType())
			}
		}
		g.Sp = p.span(start)
		out = append(out, g)
		if !p.accept(token.Comma) {
			break
		}
	}
	p.expectGt()
	return out
}

// parseFn parses a function. needBody is false inside traits, where a
// signature without a body is allowed.
func (p *parser) parseFn(start int, doc string, pub, unsafe, needBody bool) *ast.FnDecl {
	p.expect(token.KwFn, "")
	fn := &ast.FnDecl{Doc: doc, Pub: pub, Unsafe: unsafe}
	fn.Name = p.ident("function name")
	fn.Generics = p.parseGenerics()
	p.expect(token.LParen, "`(`")
	first := true
	for !p.at(token.RParen) && !p.at(token.EOF) {
		if first && p.parseSelfParam(fn) {
			first = false
			if !p.accept(token.Comma) {
				break
			}
			continue
		}
		first = false
		pstart := p.tok().Span.Start
		prm := &ast.Param{Mut: p.accept(token.KwMut)}
		prm.Name = p.ident("parameter name")
		p.expect(token.Colon, "`:` and a parameter type")
		prm.Type = p.parseType()
		prm.Sp = p.span(pstart)
		fn.Params = append(fn.Params, prm)
		if !p.accept(token.Comma) {
			break
		}
	}
	p.expect(token.RParen, "`,` or `)`")
	if p.accept(token.Arrow) {
		fn.Result = p.parseType()
	}
	if p.at(token.LBrace) {
		fn.Body = p.parseBlock()
	} else if needBody {
		d := p.unexpected("`{` to start the function body")
		if p.at(token.Newline) && p.peek(1).Kind == token.LBrace {
			d.WithHelp("put `{` on the same line as the function signature").
				WithFix(diagnostics.Always, "move `{` to the end of the signature line",
					diagnostics.Edit{Span: source.Span{Start: p.prevEnd(), End: p.peek(1).Span.Start}, NewText: " "})
			p.next()
			fn.Body = p.parseBlock()
		}
	}
	fn.Sp = p.span(start)
	return fn
}

func (p *parser) parseSelfParam(fn *ast.FnDecl) bool {
	start := p.tok().Span.Start
	switch {
	case p.at(token.KwSelf):
		p.next()
		fn.Self = ast.SelfValue
	case p.at(token.KwMut) && p.peek(1).Kind == token.KwSelf:
		p.next()
		p.next()
		fn.Self = ast.SelfMutVal
	case p.at(token.Amp) && p.peek(1).Kind == token.KwSelf:
		p.next()
		p.next()
		fn.Self = ast.SelfRef
	case p.at(token.Amp) && p.peek(1).Kind == token.KwMut && p.peek(2).Kind == token.KwSelf:
		p.next()
		p.next()
		p.next()
		fn.Self = ast.SelfMutRef
	default:
		return false
	}
	fn.SelfSpan = p.span(start)
	return true
}

func (p *parser) parseTypeDecl(start int, doc string, pub bool) ast.Decl {
	p.next() // type
	d := &ast.TypeDecl{Doc: doc, Pub: pub}
	d.Name = p.ident("type name")
	d.Generics = p.parseGenerics()
	p.expect(token.Assign, "`=`")
	if p.at(token.LBrace) {
		st := &ast.StructType{}
		sstart := p.next().Span.Start
		st.Fields = p.parseFields()
		p.expect(token.RBrace, "`}`")
		st.Sp = p.span(sstart)
		d.Type = st
	} else {
		d.Type = p.parseType()
	}
	d.Sp = p.span(start)
	return d
}

// parseFields parses struct fields up to (not including) `}`. Fields are
// separated by newlines or commas.
func (p *parser) parseFields() []*ast.Field {
	var out []*ast.Field
	for {
		p.skipSeps()
		if p.at(token.RBrace) || p.at(token.EOF) {
			return out
		}
		start := p.tok().Span.Start
		f := &ast.Field{Doc: p.docFor(start), Pub: p.accept(token.KwPub)}
		f.Name = p.ident("field name")
		p.expect(token.Colon, "`:` and a field type")
		f.Type = p.parseType()
		f.Sp = p.span(start)
		out = append(out, f)
		if !p.at(token.Comma) && !p.at(token.Newline) && !p.at(token.RBrace) {
			p.unexpected("`,`, newline or `}` after field")
			p.sync()
		}
	}
}

// skipSeps skips newlines and commas between list items in braces.
func (p *parser) skipSeps() {
	for p.at(token.Newline) || p.at(token.Comma) {
		p.next()
	}
}

func (p *parser) parseEnum(start int, doc string, pub bool) ast.Decl {
	p.next() // enum
	d := &ast.EnumDecl{Doc: doc, Pub: pub}
	d.Name = p.ident("enum name")
	d.Generics = p.parseGenerics()
	p.expect(token.LBrace, "`{`")
	for {
		p.skipSeps()
		if p.at(token.RBrace) || p.at(token.EOF) {
			break
		}
		vstart := p.tok().Span.Start
		v := &ast.Variant{Doc: p.docFor(vstart), Name: p.ident("variant name")}
		if p.accept(token.LParen) {
			for !p.at(token.RParen) && !p.at(token.EOF) {
				v.Tuple = append(v.Tuple, p.parseType())
				if !p.accept(token.Comma) {
					break
				}
			}
			p.expect(token.RParen, "`)`")
		} else if p.accept(token.LBrace) {
			v.Struct = true
			v.Fields = p.parseFields()
			p.expect(token.RBrace, "`}`")
		}
		v.Sp = p.span(vstart)
		d.Variants = append(d.Variants, v)
		if !p.at(token.Comma) && !p.at(token.Newline) && !p.at(token.RBrace) {
			p.unexpected("`,`, newline or `}` after variant")
			p.sync()
		}
	}
	p.expect(token.RBrace, "`}`")
	d.Sp = p.span(start)
	return d
}

func (p *parser) parseMethods(inTrait bool) []*ast.FnDecl {
	p.expect(token.LBrace, "`{`")
	var out []*ast.FnDecl
	for {
		p.skipTerms()
		if p.at(token.RBrace) || p.at(token.EOF) {
			break
		}
		start := p.tok().Span.Start
		doc := p.docFor(start)
		pub := p.accept(token.KwPub)
		unsafe := false
		if p.at(token.KwUnsafe) && p.peek(1).Kind == token.KwFn {
			p.next()
			unsafe = true
		}
		if !p.at(token.KwFn) {
			p.unexpected("`fn`")
			p.sync()
			continue
		}
		out = append(out, p.parseFn(start, doc, pub, unsafe, !inTrait))
		if !p.at(token.Newline) && !p.at(token.Semicolon) && !p.at(token.RBrace) {
			p.unexpected("newline after method")
			p.sync()
		}
	}
	p.expect(token.RBrace, "`}`")
	return out
}

func (p *parser) parseTrait(start int, doc string, pub bool) ast.Decl {
	p.next() // trait
	d := &ast.TraitDecl{Doc: doc, Pub: pub}
	d.Name = p.ident("trait name")
	d.Generics = p.parseGenerics()
	d.Methods = p.parseMethods(true)
	d.Sp = p.span(start)
	return d
}

func (p *parser) parseImpl(start int) ast.Decl {
	p.next() // impl
	d := &ast.ImplDecl{Generics: p.parseGenerics()}
	t := p.parseType()
	if p.accept(token.KwFor) {
		d.Trait = t
		d.Type = p.parseType()
	} else {
		d.Type = t
	}
	d.Methods = p.parseMethods(false)
	d.Sp = p.span(start)
	return d
}

func (p *parser) parseConst(start int, doc string, pub bool) ast.Decl {
	p.next() // const
	d := &ast.ConstDecl{Doc: doc, Pub: pub}
	d.Name = p.ident("constant name")
	if p.accept(token.Colon) {
		d.Type = p.parseType()
	}
	p.expect(token.Assign, "`=` and a value")
	d.Value = p.parseExpr(false)
	d.Sp = p.span(start)
	return d
}

func (p *parser) parseUse(start int, pub bool) ast.Decl {
	p.next() // use
	d := &ast.UseDecl{Pub: pub, Path: p.parsePath()}
	if p.accept(token.KwAs) {
		d.Alias = p.ident("alias name")
	}
	d.Sp = p.span(start)
	return d
}

// ---------------------------------------------------------------------------
// Types

func (p *parser) parseType() ast.TypeExpr {
	start := p.tok().Span.Start
	switch p.tok().Kind {
	case token.Amp, token.AndAnd:
		if p.at(token.AndAnd) {
			// `&&T` is `& &T`: split the token.
			t := p.tok()
			p.toks[p.pos] = token.Token{Kind: token.Amp, Text: "&", Span: source.Span{Start: t.Span.Start + 1, End: t.Span.End}}
		} else {
			p.next()
		}
		r := &ast.RefType{Mut: p.accept(token.KwMut)}
		r.Elem = p.parseType()
		r.Sp = p.span(start)
		return r
	case token.LParen:
		p.next()
		var elems []ast.TypeExpr
		trailingComma := false
		for !p.at(token.RParen) && !p.at(token.EOF) {
			elems = append(elems, p.parseType())
			trailingComma = false
			if !p.accept(token.Comma) {
				break
			}
			trailingComma = true
		}
		p.expect(token.RParen, "`)`")
		if len(elems) == 1 && !trailingComma {
			return elems[0]
		}
		t := &ast.TupleType{Elems: elems}
		t.Sp = p.span(start)
		return t
	case token.LBracket:
		p.next()
		elem := p.parseType()
		if p.accept(token.Semicolon) {
			a := &ast.ArrayType{Elem: elem, Len: p.parseExpr(false)}
			p.expect(token.RBracket, "`]`")
			a.Sp = p.span(start)
			return a
		}
		p.expect(token.RBracket, "`]` or `;`")
		s := &ast.SliceType{Elem: elem}
		s.Sp = p.span(start)
		return s
	case token.KwFn:
		p.next()
		ft := &ast.FnType{}
		p.expect(token.LParen, "`(`")
		for !p.at(token.RParen) && !p.at(token.EOF) {
			ft.Params = append(ft.Params, p.parseType())
			if !p.accept(token.Comma) {
				break
			}
		}
		p.expect(token.RParen, "`)`")
		if p.accept(token.Arrow) {
			ft.Result = p.parseType()
		}
		ft.Sp = p.span(start)
		return ft
	case token.KwSelfType:
		p.next()
		return &ast.SelfType{Base: ast.Base{Sp: p.span(start)}}
	case token.Ident:
		nt := &ast.NamedType{Path: p.parsePath()}
		if p.at(token.Lt) {
			p.next()
			for !p.at(token.Gt) && !p.at(token.Shr) && !p.at(token.EOF) {
				nt.Args = append(nt.Args, p.parseType())
				if !p.accept(token.Comma) {
					break
				}
			}
			p.expectGt()
		}
		nt.Sp = p.span(start)
		return nt
	}
	p.unexpected("a type")
	return &ast.BadType{Base: ast.Base{Sp: p.tok().Span}}
}

// ---------------------------------------------------------------------------
// Statements and blocks

func (p *parser) parseBlock() *ast.Block {
	start := p.tok().Span.Start
	b := &ast.Block{}
	if !p.at(token.LBrace) {
		p.unexpected("`{`")
		b.Sp = source.Span{Start: start, End: start}
		return b
	}
	p.next()
	for {
		p.skipNewlines()
		for p.at(token.Semicolon) {
			p.next()
			p.skipNewlines()
		}
		if p.at(token.RBrace) || p.at(token.EOF) {
			break
		}
		before := p.pos
		s := p.parseStmt()
		b.Stmts = append(b.Stmts, s)
		switch {
		case p.at(token.Semicolon):
			if es, ok := s.(*ast.ExprStmt); ok {
				es.Semi = true
			}
			p.next()
		case p.at(token.Newline):
			p.next()
		case p.at(token.RBrace), p.at(token.EOF):
		case isBlockLike(s):
			// `if x {} foo()` on one line is allowed after block-like
			// expressions.
		default:
			if p.lastErr != p.pos {
				p.errorAt("NEX-E-PARSE-002", p.tok().Span, "expected newline or `;` after statement, found %s", describe(p.tok())).
					WithHelp("put each statement on its own line, or separate them with `;`")
			}
			p.sync()
		}
		if p.pos == before {
			p.next() // guarantee progress
		}
	}
	p.expect(token.RBrace, "`}`")
	if n := len(b.Stmts); n > 0 {
		if es, ok := b.Stmts[n-1].(*ast.ExprStmt); ok && !es.Semi {
			b.Tail = es.X
			b.Stmts = b.Stmts[:n-1]
		}
	}
	b.Sp = p.span(start)
	return b
}

func isBlockLike(s ast.Stmt) bool {
	es, ok := s.(*ast.ExprStmt)
	if !ok {
		return false
	}
	switch es.X.(type) {
	case *ast.Block, *ast.IfExpr, *ast.WhileExpr, *ast.LoopExpr, *ast.ForExpr, *ast.MatchExpr, *ast.UnsafeExpr:
		return true
	}
	return false
}

func (p *parser) parseStmt() ast.Stmt {
	start := p.tok().Span.Start
	if p.at(token.KwLet) {
		p.next()
		s := &ast.LetStmt{Mut: p.accept(token.KwMut)}
		if t := p.tok(); t.Kind == token.Underscore {
			// `let _ = f()` evaluates and discards a value.
			p.next()
			s.Name = &ast.Ident{Base: ast.Base{Sp: t.Span}, Name: "_"}
		} else {
			s.Name = p.ident("variable name")
		}
		if p.accept(token.Colon) {
			s.Type = p.parseType()
		}
		if p.accept(token.Assign) {
			s.Value = p.parseExpr(false)
		}
		s.Sp = p.span(start)
		return s
	}
	x := p.parseExpr(false)
	if p.tok().Kind.IsAssignOp() {
		opTok := p.next()
		if !isPlace(x) {
			p.diags.Report("NEX-E-PARSE-004", p.file, x.Span(), "invalid assignment target").
				WithHelp("only variables, fields, index expressions and dereferences can be assigned to")
		}
		s := &ast.AssignStmt{Target: x, Op: opTok.Kind, OpSpan: opTok.Span, Value: p.parseExpr(false)}
		s.Sp = p.span(start)
		return s
	}
	s := &ast.ExprStmt{X: x}
	s.Sp = p.span(start)
	return s
}

func isPlace(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.IdentExpr, *ast.FieldExpr, *ast.IndexExpr, *ast.BadExpr, *ast.SelfExpr:
		return true
	case *ast.UnaryExpr:
		return x.Op == token.Star
	case *ast.ParenExpr:
		return isPlace(x.X)
	}
	return false
}

// ---------------------------------------------------------------------------
// Expressions

// Binary operator precedences; higher binds tighter. 0 means not a binary
// operator.
func binPrec(k token.Kind) int {
	switch k {
	case token.OrOr:
		return 1
	case token.AndAnd:
		return 2
	case token.Eq, token.NotEq, token.Lt, token.LtEq, token.Gt, token.GtEq:
		return 3
	case token.Pipe:
		return 4
	case token.Caret:
		return 5
	case token.Amp:
		return 6
	case token.Shl, token.Shr:
		return 7
	case token.Plus, token.Minus, token.PlusPct, token.MinusPct:
		return 8
	case token.Star, token.Slash, token.Percent, token.StarPct:
		return 9
	case token.KwAs:
		return 10
	}
	return 0
}

const cmpPrec = 3

// parseExpr parses a full expression. noStruct disables struct literals,
// which is required in the heads of `if`, `while`, `for` and `match` so that
// `if x { ... }` parses as a condition followed by a block.
func (p *parser) parseExpr(noStruct bool) ast.Expr {
	start := p.tok().Span.Start
	if p.at(token.DotDot) || p.at(token.DotDotEq) {
		incl := p.next().Kind == token.DotDotEq
		r := &ast.RangeExpr{Inclusive: incl}
		if canStartExpr(p.tok().Kind) {
			r.Hi = p.parseBinary(1, noStruct)
		}
		r.Sp = p.span(start)
		return r
	}
	x := p.parseBinary(1, noStruct)
	if p.at(token.DotDot) || p.at(token.DotDotEq) {
		incl := p.next().Kind == token.DotDotEq
		r := &ast.RangeExpr{Lo: x, Inclusive: incl}
		if canStartExpr(p.tok().Kind) && !(noStruct && p.at(token.LBrace)) {
			r.Hi = p.parseBinary(1, noStruct)
		}
		r.Sp = p.span(start)
		return r
	}
	return x
}

func canStartExpr(k token.Kind) bool {
	switch k {
	case token.Ident, token.Int, token.Float, token.String, token.Char, token.KwTrue, token.KwFalse,
		token.KwSelf, token.KwSelfType, token.LParen, token.LBracket, token.LBrace, token.Minus, token.Bang,
		token.Star, token.Amp, token.AndAnd, token.Pipe, token.OrOr, token.KwIf, token.KwWhile, token.KwLoop,
		token.KwFor, token.KwMatch, token.KwUnsafe, token.KwReturn, token.KwBreak, token.KwContinue:
		return true
	}
	return false
}

func isComparison(k token.Kind) bool { return binPrec(k) == cmpPrec }

func (p *parser) parseBinary(minPrec int, noStruct bool) ast.Expr {
	start := p.tok().Span.Start
	x := p.parseUnary(noStruct)
	lastCmp := false
	for {
		op := p.tok()
		prec := binPrec(op.Kind)
		if prec == 0 || prec < minPrec {
			return x
		}
		p.next()
		if op.Kind == token.KwAs {
			c := &ast.CastExpr{X: x, Type: p.parseType()}
			c.Sp = p.span(start)
			x = c
			continue
		}
		if isComparison(op.Kind) && lastCmp {
			p.errorAt("NEX-E-PARSE-003", op.Span, "comparison operators cannot be chained").
				WithHelp("split the comparison with `&&`, e.g. `a < b && b < c`")
		}
		chained := isComparison(op.Kind) && lastCmp
		y := p.parseBinary(prec+1, noStruct)
		b := &ast.BinaryExpr{Op: op.Kind, OpSpan: op.Span, X: x, Y: y}
		b.Sp = p.span(start)
		x = b
		if chained {
			// Already reported; a BadExpr keeps the checker from
			// reporting a follow-on type error.
			x = &ast.BadExpr{Base: ast.Base{Sp: b.Sp}}
		}
		lastCmp = isComparison(op.Kind)
	}
}

func (p *parser) parseUnary(noStruct bool) ast.Expr {
	start := p.tok().Span.Start
	switch p.tok().Kind {
	case token.Minus, token.Bang, token.Star:
		op := p.next().Kind
		u := &ast.UnaryExpr{Op: op, X: p.parseUnary(noStruct)}
		u.Sp = p.span(start)
		return u
	case token.Amp, token.AndAnd:
		if p.at(token.AndAnd) {
			t := p.tok()
			p.toks[p.pos] = token.Token{Kind: token.Amp, Text: "&", Span: source.Span{Start: t.Span.Start + 1, End: t.Span.End}}
		} else {
			p.next()
		}
		r := &ast.RefExpr{Mut: p.accept(token.KwMut)}
		r.X = p.parseUnary(noStruct)
		r.Sp = p.span(start)
		return r
	}
	return p.parsePostfix(p.parsePrimary(noStruct), noStruct)
}

func isPath(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.IdentExpr:
		return true
	case *ast.FieldExpr:
		return isPath(x.X)
	}
	return false
}

func (p *parser) parsePostfix(x ast.Expr, noStruct bool) ast.Expr {
	start := x.Span().Start
	if p.at(token.LBrace) && !noStruct && isPath(x) {
		x = p.parseStructLit(x)
	}
	for {
		switch p.tok().Kind {
		case token.LParen:
			p.next()
			c := &ast.CallExpr{Fun: x, Args: p.parseExprList(token.RParen)}
			p.expect(token.RParen, "`,` or `)`")
			c.Sp = p.span(start)
			x = c
		case token.Dot:
			p.next()
			f := &ast.FieldExpr{X: x, Name: p.ident("field or method name")}
			f.Sp = p.span(start)
			x = f
		case token.LBracket:
			p.next()
			ix := &ast.IndexExpr{X: x, Index: p.parseExpr(false)}
			p.expect(token.RBracket, "`]`")
			ix.Sp = p.span(start)
			x = ix
		case token.Question:
			p.next()
			x = &ast.TryExpr{Base: ast.Base{Sp: p.span(start)}, X: x}
		default:
			return x
		}
	}
}

func (p *parser) parseExprList(end token.Kind) []ast.Expr {
	var out []ast.Expr
	for !p.at(end) && !p.at(token.EOF) {
		out = append(out, p.parseExpr(false))
		if !p.accept(token.Comma) {
			break
		}
	}
	return out
}

func (p *parser) parseStructLit(typ ast.Expr) ast.Expr {
	start := typ.Span().Start
	p.next() // {
	s := &ast.StructLit{Type: typ}
	for {
		p.skipSeps()
		if p.at(token.RBrace) || p.at(token.EOF) {
			break
		}
		fstart := p.tok().Span.Start
		fi := &ast.FieldInit{Name: p.ident("field name")}
		if p.accept(token.Colon) {
			fi.Value = p.parseExpr(false)
		}
		fi.Sp = p.span(fstart)
		s.Fields = append(s.Fields, fi)
		if !p.at(token.Comma) && !p.at(token.Newline) && !p.at(token.RBrace) {
			p.unexpected("`,`, newline or `}` in struct literal")
			p.sync()
		}
	}
	p.expect(token.RBrace, "`}`")
	s.Sp = p.span(start)
	return s
}

func (p *parser) parsePrimary(noStruct bool) ast.Expr {
	t := p.tok()
	start := t.Span.Start
	switch t.Kind {
	case token.Int:
		p.next()
		return &ast.IntLit{Base: ast.Base{Sp: t.Span}, Text: t.Text}
	case token.Float:
		p.next()
		return &ast.FloatLit{Base: ast.Base{Sp: t.Span}, Text: t.Text}
	case token.String:
		p.next()
		return &ast.StringLit{Base: ast.Base{Sp: t.Span}, Text: t.Text, Value: lexer.DecodeString(t.Text)}
	case token.Char:
		p.next()
		return &ast.CharLit{Base: ast.Base{Sp: t.Span}, Text: t.Text, Value: lexer.DecodeChar(t.Text)}
	case token.KwTrue, token.KwFalse:
		p.next()
		return &ast.BoolLit{Base: ast.Base{Sp: t.Span}, Value: t.Kind == token.KwTrue}
	case token.Ident:
		p.next()
		return &ast.IdentExpr{Base: ast.Base{Sp: t.Span}, Name: &ast.Ident{Base: ast.Base{Sp: t.Span}, Name: t.Text}}
	case token.KwSelfType:
		p.next()
		return &ast.IdentExpr{Base: ast.Base{Sp: t.Span}, Name: &ast.Ident{Base: ast.Base{Sp: t.Span}, Name: "Self"}}
	case token.KwSelf:
		p.next()
		return &ast.SelfExpr{Base: ast.Base{Sp: t.Span}}
	case token.LParen:
		p.next()
		if p.accept(token.RParen) {
			return &ast.UnitLit{Base: ast.Base{Sp: p.span(start)}}
		}
		x := p.parseExpr(false)
		if p.at(token.Comma) {
			tup := &ast.TupleExpr{Elems: []ast.Expr{x}}
			for p.accept(token.Comma) && !p.at(token.RParen) {
				tup.Elems = append(tup.Elems, p.parseExpr(false))
			}
			p.expect(token.RParen, "`)`")
			tup.Sp = p.span(start)
			return tup
		}
		p.expect(token.RParen, "`)`")
		return &ast.ParenExpr{Base: ast.Base{Sp: p.span(start)}, X: x}
	case token.LBracket:
		p.next()
		a := &ast.ArrayLit{Elems: p.parseExprList(token.RBracket)}
		p.expect(token.RBracket, "`,` or `]`")
		a.Sp = p.span(start)
		return a
	case token.LBrace:
		return p.parseBlock()
	case token.KwIf:
		return p.parseIf()
	case token.KwWhile:
		p.next()
		w := &ast.WhileExpr{Cond: p.parseExpr(true)}
		w.Body = p.parseBlock()
		w.Sp = p.span(start)
		return w
	case token.KwLoop:
		p.next()
		l := &ast.LoopExpr{Body: p.parseBlock()}
		l.Sp = p.span(start)
		return l
	case token.KwFor:
		p.next()
		f := &ast.ForExpr{Pattern: p.parsePattern()}
		p.expect(token.KwIn, "`in`")
		f.Iter = p.parseExpr(true)
		f.Body = p.parseBlock()
		f.Sp = p.span(start)
		return f
	case token.KwMatch:
		return p.parseMatch()
	case token.KwUnsafe:
		p.next()
		u := &ast.UnsafeExpr{Body: p.parseBlock()}
		u.Sp = p.span(start)
		return u
	case token.Pipe, token.OrOr:
		return p.parseClosure()
	case token.KwReturn:
		p.next()
		r := &ast.ReturnExpr{}
		if canStartExpr(p.tok().Kind) {
			r.X = p.parseExpr(noStruct)
		}
		r.Sp = p.span(start)
		return r
	case token.KwBreak:
		p.next()
		b := &ast.BreakExpr{}
		if canStartExpr(p.tok().Kind) && !p.at(token.LBrace) {
			b.X = p.parseExpr(noStruct)
		}
		b.Sp = p.span(start)
		return b
	case token.KwContinue:
		p.next()
		return &ast.ContinueExpr{Base: ast.Base{Sp: t.Span}}
	}
	p.unexpected("an expression")
	return &ast.BadExpr{Base: ast.Base{Sp: source.Span{Start: t.Span.Start, End: t.Span.Start}}}
}

func (p *parser) parseIf() ast.Expr {
	start := p.next().Span.Start // if
	e := &ast.IfExpr{Cond: p.parseExpr(true)}
	e.Then = p.parseBlock()
	// Allow `else` on the line after the closing `}`.
	if p.at(token.Newline) && p.peek(1).Kind == token.KwElse {
		p.next()
	}
	if p.accept(token.KwElse) {
		if p.at(token.KwIf) {
			e.Else = p.parseIf()
		} else {
			e.Else = p.parseBlock()
		}
	}
	e.Sp = p.span(start)
	return e
}

func (p *parser) parseMatch() ast.Expr {
	start := p.next().Span.Start // match
	m := &ast.MatchExpr{X: p.parseExpr(true)}
	p.expect(token.LBrace, "`{`")
	for {
		p.skipSeps()
		if p.at(token.RBrace) || p.at(token.EOF) {
			break
		}
		astart := p.tok().Span.Start
		arm := &ast.MatchArm{Pattern: p.parsePattern()}
		if p.accept(token.KwIf) {
			arm.Guard = p.parseExpr(false)
		}
		p.expect(token.FatArrow, "`=>`")
		arm.Body = p.parseExpr(false)
		arm.Sp = p.span(astart)
		m.Arms = append(m.Arms, arm)
		if !p.at(token.Comma) && !p.at(token.Newline) && !p.at(token.RBrace) {
			p.unexpected("`,`, newline or `}` after match arm")
			p.sync()
		}
	}
	p.expect(token.RBrace, "`}`")
	m.Sp = p.span(start)
	return m
}

func (p *parser) parseClosure() ast.Expr {
	start := p.tok().Span.Start
	c := &ast.ClosureExpr{}
	if !p.accept(token.OrOr) {
		p.next() // |
		for !p.at(token.Pipe) && !p.at(token.EOF) {
			pstart := p.tok().Span.Start
			cp := &ast.ClosureParam{Name: p.ident("parameter name")}
			if p.accept(token.Colon) {
				cp.Type = p.parseType()
			}
			cp.Sp = p.span(pstart)
			c.Params = append(c.Params, cp)
			if !p.accept(token.Comma) {
				break
			}
		}
		p.expect(token.Pipe, "`|`")
	}
	if p.accept(token.Arrow) {
		c.Result = p.parseType()
		c.Body = p.parseBlock()
	} else {
		c.Body = p.parseExpr(false)
	}
	c.Sp = p.span(start)
	return c
}

// ---------------------------------------------------------------------------
// Patterns

func (p *parser) parsePattern() ast.Pattern {
	start := p.tok().Span.Start
	first := p.parsePrimaryPattern()
	if !p.at(token.Pipe) {
		return first
	}
	or := &ast.OrPat{Alts: []ast.Pattern{first}}
	for p.accept(token.Pipe) {
		or.Alts = append(or.Alts, p.parsePrimaryPattern())
	}
	or.Sp = p.span(start)
	return or
}

func (p *parser) parsePrimaryPattern() ast.Pattern {
	t := p.tok()
	start := t.Span.Start
	switch t.Kind {
	case token.Underscore:
		p.next()
		return &ast.WildcardPat{Base: ast.Base{Sp: t.Span}}
	case token.KwMut:
		p.next()
		b := &ast.BindingPat{Mut: true, Name: p.ident("binding name")}
		b.Sp = p.span(start)
		return b
	case token.Int, token.Float, token.String, token.Char, token.KwTrue, token.KwFalse, token.Minus:
		lo := p.parseLiteralPatExpr()
		if p.at(token.DotDot) || p.at(token.DotDotEq) {
			incl := p.next().Kind == token.DotDotEq
			r := &ast.RangePat{Lo: lo, Inclusive: incl, Hi: p.parseLiteralPatExpr()}
			r.Sp = p.span(start)
			return r
		}
		return &ast.LiteralPat{Base: ast.Base{Sp: p.span(start)}, Value: lo}
	case token.LParen:
		p.next()
		tp := &ast.TuplePat{}
		for !p.at(token.RParen) && !p.at(token.EOF) {
			tp.Elems = append(tp.Elems, p.parsePattern())
			if !p.accept(token.Comma) {
				break
			}
		}
		p.expect(token.RParen, "`)`")
		tp.Sp = p.span(start)
		return tp
	case token.Ident, token.KwSelfType:
		var path []*ast.Ident
		if p.at(token.KwSelfType) {
			p.next()
			path = append(path, &ast.Ident{Base: ast.Base{Sp: t.Span}, Name: "Self"})
			for p.accept(token.Dot) {
				path = append(path, p.ident("variant name"))
			}
		} else {
			path = p.parsePath()
		}
		switch {
		case p.at(token.LParen):
			p.next()
			v := &ast.VariantPat{Path: path, HasArgs: true}
			for !p.at(token.RParen) && !p.at(token.EOF) {
				v.Args = append(v.Args, p.parsePattern())
				if !p.accept(token.Comma) {
					break
				}
			}
			p.expect(token.RParen, "`)`")
			v.Sp = p.span(start)
			return v
		case p.at(token.LBrace):
			p.next()
			sp := &ast.StructPat{Path: path}
			for {
				p.skipSeps()
				if p.at(token.RBrace) || p.at(token.EOF) {
					break
				}
				if p.accept(token.DotDot) {
					sp.Rest = true
					continue
				}
				fstart := p.tok().Span.Start
				fp := &ast.FieldPat{Name: p.ident("field name")}
				if p.accept(token.Colon) {
					fp.Pattern = p.parsePattern()
				}
				fp.Sp = p.span(fstart)
				sp.Fields = append(sp.Fields, fp)
				if !p.at(token.Comma) && !p.at(token.Newline) && !p.at(token.RBrace) {
					p.unexpected("`,`, newline or `}` in struct pattern")
					p.sync()
				}
			}
			p.expect(token.RBrace, "`}`")
			sp.Sp = p.span(start)
			return sp
		case len(path) > 1:
			v := &ast.VariantPat{Path: path}
			v.Sp = p.span(start)
			return v
		}
		b := &ast.BindingPat{Name: path[0]}
		b.Sp = p.span(start)
		return b
	}
	p.unexpected("a pattern")
	return &ast.BadPat{Base: ast.Base{Sp: source.Span{Start: start, End: start}}}
}

func (p *parser) parseLiteralPatExpr() ast.Expr {
	start := p.tok().Span.Start
	if p.at(token.Minus) {
		p.next()
		if !p.at(token.Int) && !p.at(token.Float) {
			p.unexpected("a number after `-`")
			return &ast.BadExpr{Base: ast.Base{Sp: p.span(start)}}
		}
		x := p.parsePrimary(true)
		return &ast.UnaryExpr{Base: ast.Base{Sp: p.span(start)}, Op: token.Minus, X: x}
	}
	switch p.tok().Kind {
	case token.Int, token.Float, token.String, token.Char, token.KwTrue, token.KwFalse:
		return p.parsePrimary(true)
	}
	p.unexpected("a literal")
	return &ast.BadExpr{Base: ast.Base{Sp: p.span(start)}}
}
