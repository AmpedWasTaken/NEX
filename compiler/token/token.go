// Package token defines NEX lexical tokens. Token kinds and their spellings
// are stable: tools may depend on the names printed by `nex tokens --json`.
package token

import "github.com/AmpedWasTaken/NEX/compiler/source"

// Kind identifies a token type.
type Kind int

const (
	Invalid Kind = iota
	EOF
	Newline // a statement terminator inserted at a line break

	Ident
	Int
	Float
	String
	Char

	// Operators and punctuation.
	Plus       // +
	Minus      // -
	Star       // *
	Slash      // /
	Percent    // %
	PlusPct    // +%  wrapping addition
	MinusPct   // -%  wrapping subtraction
	StarPct    // *%  wrapping multiplication
	Amp        // &
	Pipe       // |
	Caret      // ^
	Shl        // <<
	Shr        // >>
	AndAnd     // &&
	OrOr       // ||
	Bang       // !
	Eq         // ==
	NotEq      // !=
	Lt         // <
	LtEq       // <=
	Gt         // >
	GtEq       // >=
	Assign     // =
	PlusEq     // +=
	MinusEq    // -=
	StarEq     // *=
	SlashEq    // /=
	PercentEq  // %=
	AmpEq      // &=
	PipeEq     // |=
	CaretEq    // ^=
	ShlEq      // <<=
	ShrEq      // >>=
	PlusPctEq  // +%=
	MinusPctEq // -%=
	StarPctEq  // *%=
	Arrow      // ->
	FatArrow   // =>
	Dot        // .
	DotDot     // ..
	DotDotEq   // ..=
	Comma      // ,
	Colon      // :
	Semicolon  // ;
	Question   // ?
	At         // @
	Hash       // #
	LParen     // (
	RParen     // )
	LBracket   // [
	RBracket   // ]
	LBrace     // {
	RBrace     // }
	Underscore // _

	keywordStart
	KwAs
	KwBreak
	KwConst
	KwContinue
	KwElse
	KwEnum
	KwFalse
	KwFn
	KwFor
	KwIf
	KwImpl
	KwIn
	KwLet
	KwLoop
	KwMatch
	KwModule
	KwMut
	KwPub
	KwReturn
	KwSelf     // self
	KwSelfType // Self
	KwTrait
	KwTrue
	KwType
	KwUnsafe
	KwUse
	KwWhere
	KwWhile
	// Reserved for planned features; using them is a syntax error.
	KwAsync
	KwAwait
	KwDefer
	KwEnsures
	KwExtern
	KwMacro
	KwMove
	KwRequires
	KwStatic
	KwYield
	keywordEnd
)

var names = map[Kind]string{
	Invalid: "invalid", EOF: "end of file", Newline: "newline",
	Ident: "identifier", Int: "integer literal", Float: "float literal",
	String: "string literal", Char: "character literal",
	Plus: "+", Minus: "-", Star: "*", Slash: "/", Percent: "%",
	PlusPct: "+%", MinusPct: "-%", StarPct: "*%", PlusPctEq: "+%=", MinusPctEq: "-%=", StarPctEq: "*%=",
	Amp: "&", Pipe: "|", Caret: "^", Shl: "<<", Shr: ">>",
	AndAnd: "&&", OrOr: "||", Bang: "!",
	Eq: "==", NotEq: "!=", Lt: "<", LtEq: "<=", Gt: ">", GtEq: ">=",
	Assign: "=", PlusEq: "+=", MinusEq: "-=", StarEq: "*=", SlashEq: "/=",
	PercentEq: "%=", AmpEq: "&=", PipeEq: "|=", CaretEq: "^=", ShlEq: "<<=", ShrEq: ">>=",
	Arrow: "->", FatArrow: "=>", Dot: ".", DotDot: "..", DotDotEq: "..=",
	Comma: ",", Colon: ":", Semicolon: ";", Question: "?", At: "@", Hash: "#",
	LParen: "(", RParen: ")", LBracket: "[", RBracket: "]", LBrace: "{", RBrace: "}",
	Underscore: "_",
}

// Keywords maps keyword spellings to kinds.
var Keywords = map[string]Kind{
	"as": KwAs, "break": KwBreak, "const": KwConst, "continue": KwContinue,
	"else": KwElse, "enum": KwEnum, "false": KwFalse, "fn": KwFn, "for": KwFor,
	"if": KwIf, "impl": KwImpl, "in": KwIn, "let": KwLet, "loop": KwLoop,
	"match": KwMatch, "module": KwModule, "mut": KwMut, "pub": KwPub,
	"return": KwReturn, "self": KwSelf, "Self": KwSelfType, "trait": KwTrait,
	"true": KwTrue, "type": KwType, "unsafe": KwUnsafe, "use": KwUse,
	"where": KwWhere, "while": KwWhile,
	"async": KwAsync, "await": KwAwait, "defer": KwDefer, "ensures": KwEnsures,
	"extern": KwExtern, "macro": KwMacro, "move": KwMove, "requires": KwRequires,
	"static": KwStatic, "yield": KwYield,
}

func init() {
	for s, k := range Keywords {
		names[k] = s
	}
}

// String returns the spelling of fixed tokens and a description otherwise.
func (k Kind) String() string {
	if s, ok := names[k]; ok {
		return s
	}
	return "unknown"
}

// IsKeyword reports whether k is a keyword (including reserved ones).
func (k Kind) IsKeyword() bool { return k > keywordStart && k < keywordEnd }

// IsReserved reports whether k is a keyword reserved for a future feature.
func (k Kind) IsReserved() bool { return k >= KwAsync && k < keywordEnd }

// IsAssignOp reports whether k is `=` or a compound assignment operator.
func (k Kind) IsAssignOp() bool {
	switch k {
	case Assign, PlusEq, MinusEq, StarEq, SlashEq, PercentEq, AmpEq, PipeEq, CaretEq, ShlEq, ShrEq,
		PlusPctEq, MinusPctEq, StarPctEq:
		return true
	}
	return false
}

// BinaryOf returns the binary operator of a compound assignment (`+=` → `+`).
func BinaryOf(k Kind) Kind {
	switch k {
	case PlusEq:
		return Plus
	case MinusEq:
		return Minus
	case StarEq:
		return Star
	case SlashEq:
		return Slash
	case PercentEq:
		return Percent
	case AmpEq:
		return Amp
	case PipeEq:
		return Pipe
	case CaretEq:
		return Caret
	case ShlEq:
		return Shl
	case ShrEq:
		return Shr
	case PlusPctEq:
		return PlusPct
	case MinusPctEq:
		return MinusPct
	case StarPctEq:
		return StarPct
	}
	return Invalid
}

// Token is one lexical token. Text is the exact source text; for Newline
// tokens inserted at end of file it is empty.
type Token struct {
	Kind Kind
	Text string
	Span source.Span
}

// Comment is a source comment. Comments are not tokens; the lexer returns
// them separately so the formatter and documentation tools can use them.
type Comment struct {
	Text string // including the comment markers
	Span source.Span
	Doc  bool // a `///` documentation comment
}

// IsWrapping reports whether k is a wrapping arithmetic operator (`+%`,
// `-%`, `*%`), which never panics on overflow.
func (k Kind) IsWrapping() bool { return k == PlusPct || k == MinusPct || k == StarPct }
