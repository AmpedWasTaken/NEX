package semantic

import (
	"strings"
	"unicode"

	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// Helpers that build machine-applicable fixes from source text.

func insertAt(pos int, text string) diagnostics.Edit {
	return diagnostics.Edit{Span: source.Span{Start: pos, End: pos}, NewText: text}
}

func replace(sp source.Span, text string) diagnostics.Edit {
	return diagnostics.Edit{Span: sp, NewText: text}
}

// skipSpaceBack returns the offset just after the last non-blank byte
// before pos on the same line.
func (c *checker) skipSpaceBack(pos int) int {
	b := c.file.Content
	for pos > 0 && (b[pos-1] == ' ' || b[pos-1] == '\t') {
		pos--
	}
	return pos
}

// wordBefore returns the identifier-like word that ends just before pos,
// ignoring blanks, and the offset where it starts.
func (c *checker) wordBefore(pos int) (string, int) {
	end := c.skipSpaceBack(pos)
	start := end
	for start > 0 && isWordByte(c.file.Content[start-1]) {
		start--
	}
	return string(c.file.Content[start:end]), start
}

func isWordByte(b byte) bool {
	return b == '_' || b >= 0x80 || unicode.IsLetter(rune(b)) || unicode.IsDigit(rune(b))
}

// mutSpan returns the span of a `mut ` written just before an identifier.
func (c *checker) mutSpan(identStart int) (source.Span, bool) {
	if w, start := c.wordBefore(identStart); w == "mut" {
		return source.Span{Start: start, End: identStart}, true
	}
	return source.Span{}, false
}

// canAddMut reports whether `mut ` can be inserted before the identifier
// that declares a binding: after `let`, or at the start of a parameter.
func (c *checker) canAddMut(identStart int) bool {
	if w, _ := c.wordBefore(identStart); w == "let" {
		return true
	}
	end := c.skipSpaceBack(identStart)
	return end > 0 && (c.file.Content[end-1] == '(' || c.file.Content[end-1] == ',')
}

// castFix returns edits that convert the expression at sp with `as t`, or
// nil if the expression spans several lines.
func (c *checker) castFix(sp source.Span, t string) []diagnostics.Edit {
	text := c.file.Text(sp)
	if text == "" || strings.ContainsAny(text, "\r\n") {
		return nil
	}
	if simpleExpr(text) {
		return []diagnostics.Edit{insertAt(sp.End, " as "+t)}
	}
	return []diagnostics.Edit{insertAt(sp.Start, "("), insertAt(sp.End, ") as "+t)}
}

// simpleExpr reports whether text can take an `as` suffix without
// parentheses: a name, literal, call or parenthesized expression.
func simpleExpr(text string) bool {
	if strings.HasPrefix(text, "(") && strings.HasSuffix(text, ")") && balanced(text[1:len(text)-1]) {
		return true
	}
	depth := 0
	for i, r := range text {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case depth > 0:
		case r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r):
		case r == '-' && i == 0:
		default:
			return false
		}
	}
	return depth == 0
}

func balanced(s string) bool {
	depth := 0
	for _, r := range s {
		if r == '(' {
			depth++
		} else if r == ')' {
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}
