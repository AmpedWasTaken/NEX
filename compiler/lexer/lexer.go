// Package lexer turns NEX source text into tokens.
//
// Statement termination: NEX has no mandatory semicolons. At a line break,
// the lexer emits a Newline token when all of the following hold:
//
//   - the innermost open bracket is `{` (or there is none): line breaks
//     inside `(...)` and `[...]` never end a statement;
//   - the previous token can end an expression: an identifier, a literal,
//     `true`, `false`, `self`, `Self`, `return`, `break`, `continue`, `)`,
//     `]`, `}` or `?`;
//   - the next line does not start with `.` (a method-chain continuation).
//     A next line starting with `..` (a range) does not continue.
//
// So a line ending in a binary operator, `,`, `=` or `(` continues on the
// next line. The full rules are in docs/compiler/lexer.md.
package lexer

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
)

// Result is the output of Lex.
type Result struct {
	Tokens   []token.Token
	Comments []token.Comment
}

type lexer struct {
	file   *source.File
	src    []byte
	pos    int
	diags  *diagnostics.Bag
	toks   []token.Token
	cmts   []token.Comment
	nest   []token.Kind // open brackets: LParen, LBracket or LBrace
	pendNL int          // offset of a pending line break, or -1
}

// Lex tokenizes a whole file. Errors are reported to diags; lexing always
// continues to the end of the file. The last token is always EOF.
func Lex(file *source.File, diags *diagnostics.Bag) Result {
	l := &lexer{file: file, src: file.Content, diags: diags, pendNL: -1}
	// Skip a UTF-8 byte order mark.
	if len(l.src) >= 3 && l.src[0] == 0xEF && l.src[1] == 0xBB && l.src[2] == 0xBF {
		l.pos = 3
	}
	for {
		l.skipSpaceAndComments()
		if l.pos >= len(l.src) {
			l.flushNewline(true)
			l.toks = append(l.toks, token.Token{Kind: token.EOF, Span: source.Span{Start: len(l.src), End: len(l.src)}})
			return Result{Tokens: l.toks, Comments: l.cmts}
		}
		l.flushNewline(false)
		l.next()
	}
}

func (l *lexer) errorf(code string, start, end int, format string, args ...any) *diagnostics.Diagnostic {
	return l.diags.Report(code, l.file, source.Span{Start: start, End: end}, format, args...)
}

// newlineSignificant reports whether a line break can end a statement in the
// current bracket context.
func (l *lexer) newlineSignificant() bool {
	return len(l.nest) == 0 || l.nest[len(l.nest)-1] == token.LBrace
}

func endsExpression(k token.Kind) bool {
	switch k {
	case token.Ident, token.Int, token.Float, token.String, token.Char,
		token.KwTrue, token.KwFalse, token.KwSelf, token.KwSelfType,
		token.KwReturn, token.KwBreak, token.KwContinue,
		token.RParen, token.RBracket, token.RBrace, token.Question:
		return true
	}
	return false
}

// flushNewline emits a pending Newline token if the rules allow it. It is
// called with the lexer positioned at the next token (or at EOF).
func (l *lexer) flushNewline(atEOF bool) {
	if l.pendNL < 0 && !atEOF {
		return
	}
	at := l.pendNL
	l.pendNL = -1
	if len(l.toks) == 0 || !endsExpression(l.toks[len(l.toks)-1].Kind) {
		return
	}
	if !atEOF {
		if at < 0 {
			return
		}
		// A line starting with `.` (but not `..`) continues the previous one.
		if l.peekByte(0) == '.' && l.peekByte(1) != '.' {
			return
		}
	} else if at < 0 {
		at = len(l.src)
	}
	l.toks = append(l.toks, token.Token{Kind: token.Newline, Span: source.Span{Start: at, End: at}})
}

func (l *lexer) peekByte(n int) byte {
	if l.pos+n < len(l.src) {
		return l.src[l.pos+n]
	}
	return 0
}

func (l *lexer) markNewline(at int) {
	if l.pendNL < 0 && l.newlineSignificant() {
		l.pendNL = at
	}
}

func (l *lexer) skipSpaceAndComments() {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case c == '\n':
			l.markNewline(l.pos)
			l.pos++
		case c == ' ' || c == '\t' || c == '\r':
			l.pos++
		case c == '/' && l.peekByte(1) == '/':
			start := l.pos
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
			text := strings.TrimRight(string(l.src[start:l.pos]), "\r")
			doc := strings.HasPrefix(text, "///") && !strings.HasPrefix(text, "////")
			l.cmts = append(l.cmts, token.Comment{Text: text, Span: source.Span{Start: start, End: start + len(text)}, Doc: doc})
		case c == '/' && l.peekByte(1) == '*':
			l.blockComment()
		default:
			return
		}
	}
}

func (l *lexer) blockComment() {
	start := l.pos
	l.pos += 2
	depth := 1
	for l.pos < len(l.src) && depth > 0 {
		switch {
		case l.src[l.pos] == '/' && l.peekByte(1) == '*':
			depth++
			l.pos += 2
		case l.src[l.pos] == '*' && l.peekByte(1) == '/':
			depth--
			l.pos += 2
		default:
			if l.src[l.pos] == '\n' {
				l.markNewline(l.pos)
			}
			l.pos++
		}
	}
	if depth > 0 {
		l.errorf("NEX-E-LEX-006", start, start+2, "unterminated block comment").
			WithHelp("block comments nest: every `/*` needs a matching `*/`")
	}
	l.cmts = append(l.cmts, token.Comment{Text: string(l.src[start:l.pos]), Span: source.Span{Start: start, End: l.pos}})
}

func (l *lexer) emit(kind token.Kind, start int) {
	l.toks = append(l.toks, token.Token{Kind: kind, Text: string(l.src[start:l.pos]), Span: source.Span{Start: start, End: l.pos}})
}

func isIdentStart(r rune) bool { return r == '_' || unicode.IsLetter(r) }
func isIdentPart(r rune) bool  { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }

func (l *lexer) next() {
	start := l.pos
	c := l.src[l.pos]
	r, size := utf8.DecodeRune(l.src[l.pos:])
	switch {
	case isIdentStart(r):
		for l.pos < len(l.src) {
			r, size := utf8.DecodeRune(l.src[l.pos:])
			if !isIdentPart(r) {
				break
			}
			l.pos += size
		}
		text := string(l.src[start:l.pos])
		kind := token.Ident
		if text == "_" {
			kind = token.Underscore
		} else if k, ok := token.Keywords[text]; ok {
			kind = k
		}
		l.emit(kind, start)
		return
	case c >= '0' && c <= '9':
		l.number()
		return
	case c == '"':
		l.stringLit()
		return
	case c == '\'':
		l.charLit()
		return
	}

	// Operators: longest match first.
	ops := []struct {
		text string
		kind token.Kind
	}{
		{"<<=", token.ShlEq}, {">>=", token.ShrEq}, {"..=", token.DotDotEq},
		{"+%=", token.PlusPctEq}, {"-%=", token.MinusPctEq}, {"*%=", token.StarPctEq},
		{"+%", token.PlusPct}, {"-%", token.MinusPct}, {"*%", token.StarPct},
		{"&&", token.AndAnd}, {"||", token.OrOr}, {"==", token.Eq}, {"!=", token.NotEq},
		{"<=", token.LtEq}, {">=", token.GtEq}, {"<<", token.Shl}, {">>", token.Shr},
		{"+=", token.PlusEq}, {"-=", token.MinusEq}, {"*=", token.StarEq}, {"/=", token.SlashEq},
		{"%=", token.PercentEq}, {"&=", token.AmpEq}, {"|=", token.PipeEq}, {"^=", token.CaretEq},
		{"->", token.Arrow}, {"=>", token.FatArrow}, {"..", token.DotDot},
		{"+", token.Plus}, {"-", token.Minus}, {"*", token.Star}, {"/", token.Slash},
		{"%", token.Percent}, {"&", token.Amp}, {"|", token.Pipe}, {"^", token.Caret},
		{"!", token.Bang}, {"<", token.Lt}, {">", token.Gt}, {"=", token.Assign},
		{".", token.Dot}, {",", token.Comma}, {":", token.Colon}, {";", token.Semicolon},
		{"?", token.Question}, {"@", token.At}, {"#", token.Hash},
		{"(", token.LParen}, {")", token.RParen}, {"[", token.LBracket}, {"]", token.RBracket},
		{"{", token.LBrace}, {"}", token.RBrace},
	}
	for _, op := range ops {
		if strings.HasPrefix(string(l.src[l.pos:min(l.pos+3, len(l.src))]), op.text) {
			l.pos += len(op.text)
			l.emit(op.kind, start)
			switch op.kind {
			case token.LParen, token.LBracket, token.LBrace:
				l.nest = append(l.nest, op.kind)
			case token.RParen, token.RBracket, token.RBrace:
				if len(l.nest) > 0 {
					l.nest = l.nest[:len(l.nest)-1]
				}
			}
			return
		}
	}

	l.pos += size
	if r == utf8.RuneError && size == 1 {
		l.errorf("NEX-E-LEX-001", start, l.pos, "invalid UTF-8 byte 0x%02X", c)
	} else {
		l.errorf("NEX-E-LEX-001", start, l.pos, "invalid character %q", r)
	}
	l.emit(token.Invalid, start)
}

// NumericSuffixes are the valid numeric literal suffixes.
var NumericSuffixes = []string{"i8", "i16", "i32", "i64", "isize", "u8", "u16", "u32", "u64", "usize", "f32", "f64"}

func isDigit(c byte, base int) bool {
	switch base {
	case 2:
		return c == '0' || c == '1'
	case 8:
		return c >= '0' && c <= '7'
	case 16:
		return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
	}
	return c >= '0' && c <= '9'
}

func (l *lexer) number() {
	start := l.pos
	kind := token.Int
	base := 10
	if l.src[l.pos] == '0' && l.pos+1 < len(l.src) {
		switch l.src[l.pos+1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
	}
	ok := true
	if base != 10 {
		l.pos += 2
		digits := 0
		for l.pos < len(l.src) && (isDigit(l.src[l.pos], base) || l.src[l.pos] == '_') {
			if l.src[l.pos] != '_' {
				digits++
			}
			l.pos++
		}
		// Decimal digits that are invalid for the base.
		if l.pos < len(l.src) && isDigit(l.src[l.pos], 10) {
			bad := l.pos
			for l.pos < len(l.src) && isDigit(l.src[l.pos], 16) {
				l.pos++
			}
			l.errorf("NEX-E-LEX-005", bad, bad+1, "invalid digit %q in base-%d literal", l.src[bad], base)
			ok = false
		} else if digits == 0 {
			l.errorf("NEX-E-LEX-005", start, l.pos, "missing digits after base prefix %q", string(l.src[start:start+2]))
			ok = false
		}
	} else {
		l.digits()
		// Fraction: a `.` followed by a digit. `1..2` is a range and
		// `1.foo` is a field access, so neither starts a fraction.
		if l.peekByte(0) == '.' && l.peekByte(1) >= '0' && l.peekByte(1) <= '9' {
			kind = token.Float
			l.pos++
			l.digits()
		}
		if c := l.peekByte(0); c == 'e' || c == 'E' {
			save := l.pos
			l.pos++
			if c := l.peekByte(0); c == '+' || c == '-' {
				l.pos++
			}
			if c := l.peekByte(0); c >= '0' && c <= '9' {
				kind = token.Float
				l.digits()
			} else {
				l.errorf("NEX-E-LEX-005", save, l.pos, "missing digits in exponent")
				ok = false
			}
		}
	}
	// Optional `_` separators may precede a suffix, as in `10_u8`.
	sufStart := l.pos
	for l.pos < len(l.src) && l.src[l.pos] == '_' {
		l.pos++
	}
	if l.pos < len(l.src) {
		if r, _ := utf8.DecodeRune(l.src[l.pos:]); isIdentStart(r) {
			identStart := l.pos
			for l.pos < len(l.src) {
				r, size := utf8.DecodeRune(l.src[l.pos:])
				if !isIdentPart(r) {
					break
				}
				l.pos += size
			}
			suffix := string(l.src[identStart:l.pos])
			valid := false
			for _, s := range NumericSuffixes {
				if s == suffix {
					valid = true
				}
			}
			if !valid && ok {
				l.errorf("NEX-E-LEX-005", identStart, l.pos, "invalid numeric suffix %q", suffix).
					WithHelp("valid suffixes: " + strings.Join(NumericSuffixes, ", "))
			} else if valid && base != 10 && suffix[0] == 'f' {
				l.errorf("NEX-E-LEX-005", identStart, l.pos, "float suffix %q on a base-%d literal", suffix, base)
			} else if valid && kind == token.Float && suffix[0] != 'f' {
				l.errorf("NEX-E-LEX-005", identStart, l.pos, "integer suffix %q on a float literal", suffix)
			}
		} else if l.pos > sufStart {
			// Trailing underscores are part of the digits; harmless.
		}
	}
	l.emit(kind, start)
}

func (l *lexer) digits() {
	for l.pos < len(l.src) && (isDigit(l.src[l.pos], 10) || (l.src[l.pos] == '_' && l.pos+1 < len(l.src) && isDigit(l.src[l.pos+1], 10))) {
		l.pos++
	}
}

func (l *lexer) stringLit() {
	start := l.pos
	l.pos++
	for {
		if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
			l.errorf("NEX-E-LEX-002", start, l.pos, "unterminated string literal").
				WithHelp("string literals cannot span lines; use \\n for a line break")
			l.emit(token.String, start)
			return
		}
		c := l.src[l.pos]
		if c == '"' {
			l.pos++
			l.emit(token.String, start)
			return
		}
		if c == '\\' {
			l.escape()
			continue
		}
		l.pos++
	}
}

// escape validates one escape sequence starting at the backslash.
func (l *lexer) escape() {
	start := l.pos
	l.pos++
	if l.pos >= len(l.src) {
		return
	}
	switch l.src[l.pos] {
	case 'n', 'r', 't', '\\', '"', '\'', '0':
		l.pos++
	case 'x':
		l.pos++
		if l.pos+2 <= len(l.src) && isDigit(l.src[l.pos], 16) && isDigit(l.src[l.pos+1], 16) {
			v := hexVal(l.src[l.pos])*16 + hexVal(l.src[l.pos+1])
			l.pos += 2
			if v > 0x7F {
				l.errorf("NEX-E-LEX-003", start, l.pos, "\\x escape must be at most \\x7F").
					WithHelp("use \\u{...} for characters above U+007F")
			}
		} else {
			l.errorf("NEX-E-LEX-003", start, l.pos, "\\x escape needs exactly two hex digits")
		}
	case 'u':
		l.pos++
		if l.peekByte(0) != '{' {
			l.errorf("NEX-E-LEX-003", start, l.pos, "\\u escape must be written \\u{HEX}")
			return
		}
		l.pos++
		digits, v := 0, 0
		for l.pos < len(l.src) && isDigit(l.src[l.pos], 16) {
			v = v*16 + int(hexVal(l.src[l.pos]))
			digits++
			l.pos++
		}
		if l.peekByte(0) != '}' || digits == 0 || digits > 6 {
			l.errorf("NEX-E-LEX-003", start, l.pos, "malformed \\u{...} escape")
			if l.peekByte(0) == '}' {
				l.pos++
			}
			return
		}
		l.pos++
		if v > unicode.MaxRune || (v >= 0xD800 && v <= 0xDFFF) {
			l.errorf("NEX-E-LEX-003", start, l.pos, "\\u{%X} is not a Unicode scalar value", v)
		}
	default:
		r, size := utf8.DecodeRune(l.src[l.pos:])
		if r == '\n' {
			l.errorf("NEX-E-LEX-003", start, l.pos, "invalid escape at end of line")
			return
		}
		l.pos += size
		l.errorf("NEX-E-LEX-003", start, l.pos, "invalid escape sequence \\%c", r)
	}
}

func hexVal(c byte) byte {
	switch {
	case c >= '0' && c <= '9':
		return c - '0'
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10
	default:
		return c - 'A' + 10
	}
}

func (l *lexer) charLit() {
	start := l.pos
	l.pos++
	count := 0
	for {
		if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
			l.errorf("NEX-E-LEX-004", start, l.pos, "unterminated character literal")
			l.emit(token.Char, start)
			return
		}
		c := l.src[l.pos]
		if c == '\'' {
			l.pos++
			break
		}
		if c == '\\' {
			l.escape()
		} else {
			_, size := utf8.DecodeRune(l.src[l.pos:])
			l.pos += size
		}
		count++
	}
	switch {
	case count == 0:
		l.errorf("NEX-E-LEX-004", start, l.pos, "empty character literal")
	case count > 1:
		l.errorf("NEX-E-LEX-004", start, l.pos, "character literal contains %d characters", count).
			WithHelp("use double quotes for a string: \"...\"")
	}
	l.emit(token.Char, start)
}
