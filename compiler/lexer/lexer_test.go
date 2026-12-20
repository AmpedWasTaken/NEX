package lexer

import (
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
)

func lex(src string) (Result, *diagnostics.Bag) {
	var d diagnostics.Bag
	r := Lex(source.NewFile("t.nex", []byte(src)), &d)
	return r, &d
}

// kinds renders the token kinds of src, with Newline as "NL".
func kinds(src string) string {
	r, _ := lex(src)
	var parts []string
	for _, t := range r.Tokens {
		switch t.Kind {
		case token.EOF:
		case token.Newline:
			parts = append(parts, "NL")
		case token.Ident, token.Int, token.Float, token.String, token.Char:
			parts = append(parts, t.Text)
		default:
			parts = append(parts, t.Kind.String())
		}
	}
	return strings.Join(parts, " ")
}

func TestTokens(t *testing.T) {
	tests := []struct{ src, want string }{
		{`fn main() {}`, "fn main ( ) { } NL"},
		{`let mut count: i32 = 0`, "let mut count : i32 = 0 NL"},
		{`a += 1; b <<= 2`, "a += 1 ; b <<= 2 NL"},
		{`x -> y => z`, "x -> y => z NL"},
		{`a..b a..=b`, "a .. b a ..= b NL"},
		{`&& || == != <= >= << >>`, "&& || == != <= >= << >>"},
		{`x?`, "x ? NL"},
		{`_ _x x_1`, "_ _x x_1 NL"},
		{`Self self`, "Self self NL"},
		{`0..10`, "0 .. 10 NL"},
		{`1.5 1e3 2.5e-3 7f32 10_u8 0xFF 0b1010 0o17`, "1.5 1e3 2.5e-3 7f32 10_u8 0xFF 0b1010 0o17 NL"},
		{`1.foo`, "1 . foo NL"},
		{`"a\"b" 'c' '\n'`, `"a\"b" 'c' '\n' NL`},
		{`größe`, "größe NL"},
	}
	for _, tt := range tests {
		if got := kinds(tt.src); got != tt.want {
			t.Errorf("Lex(%q)\n got: %s\nwant: %s", tt.src, got, tt.want)
		}
	}
}

func TestNewlineInsertion(t *testing.T) {
	tests := []struct{ name, src, want string }{
		{"after identifier", "a\nb", "a NL b NL"},
		{"after operator continues", "a +\nb", "a + b NL"},
		{"after comma continues", "f(a,\nb)", "f ( a , b ) NL"},
		{"inside parens ignored", "f(a\n,b\n)", "f ( a , b ) NL"},
		{"inside brackets ignored", "[a\nb]", "[ a b ] NL"},
		{"inside braces significant", "{a\nb}", "{ a NL b } NL"},
		{"braces inside parens", "f({a\nb})", "f ( { a NL b } ) NL"},
		{"leading dot continues", "a\n.b()", "a . b ( ) NL"},
		{"leading range does not continue", "a\n..b", "a NL .. b NL"},
		{"blank lines collapse", "a\n\n\nb", "a NL b NL"},
		{"comment then newline", "a // c\nb", "a NL b NL"},
		{"block comment spanning lines", "a /* x\ny */ b", "a NL b NL"},
		{"after return", "return\nx", "return NL x NL"},
		{"after closing brace", "}\nx", "} NL x NL"},
		{"after question mark", "x?\ny", "x ? NL y NL"},
		{"after keyword fn does not", "fn\nmain", "fn main NL"},
	}
	for _, tt := range tests {
		if got := kinds(tt.src); got != tt.want {
			t.Errorf("%s: Lex(%q)\n got: %s\nwant: %s", tt.name, tt.src, got, tt.want)
		}
	}
}

func TestPositions(t *testing.T) {
	src := "fn main() {\n    println(\"hé\")\n}\n"
	f := source.NewFile("t.nex", []byte(src))
	var d diagnostics.Bag
	r := Lex(f, &d)
	var found bool
	for _, tok := range r.Tokens {
		if tok.Kind == token.Ident && tok.Text == "println" {
			p := f.Position(tok.Span.Start)
			if p.Line != 2 || p.Column != 5 {
				t.Errorf("println at %d:%d, want 2:5", p.Line, p.Column)
			}
			found = true
		}
		if tok.Kind == token.RParen && tok.Span.Start > 20 {
			// Columns count code points: `é` is one column.
			p := f.Position(tok.Span.Start)
			if p.Column != 17 {
				t.Errorf(") at column %d, want 17", p.Column)
			}
		}
	}
	if !found {
		t.Fatal("println not found")
	}
}

func TestComments(t *testing.T) {
	r, d := lex("/// doc\n// plain\n/* a /* nested */ b */ x")
	if d.Len() != 0 {
		t.Fatalf("unexpected diagnostics: %d", d.Len())
	}
	if len(r.Comments) != 3 {
		t.Fatalf("got %d comments, want 3", len(r.Comments))
	}
	if !r.Comments[0].Doc || r.Comments[1].Doc {
		t.Errorf("doc flags wrong: %+v", r.Comments)
	}
	if r.Tokens[0].Text != "x" {
		t.Errorf("first token %q, want x", r.Tokens[0].Text)
	}
}

func TestDecode(t *testing.T) {
	if got := DecodeString(`"a\tb\n\x41\u{1F600}\\\""`); got != "a\tb\nA\U0001F600\\\"" {
		t.Errorf("DecodeString = %q", got)
	}
	if got := DecodeChar(`'\u{E9}'`); got != 'é' {
		t.Errorf("DecodeChar = %q", got)
	}
	tests := []struct{ in, digits, suffix string }{
		{"10_u8", "10", "u8"},
		{"1_000", "1000", ""},
		{"0xFF", "0xFF", ""},
		{"0xf32", "0xf32", ""},
		{"0xFFu8", "0xFF", "u8"},
		{"7f32", "7", "f32"},
		{"1.5e3f64", "1.5e3", "f64"},
	}
	for _, tt := range tests {
		d, s := SplitNumber(tt.in)
		if d != tt.digits || s != tt.suffix {
			t.Errorf("SplitNumber(%q) = %q, %q; want %q, %q", tt.in, d, s, tt.digits, tt.suffix)
		}
	}
}

func TestErrors(t *testing.T) {
	tests := []struct{ src, code string }{
		{"$", "NEX-E-LEX-001"},
		{"\"abc", "NEX-E-LEX-002"},
		{"\"abc\ndef\"", "NEX-E-LEX-002"},
		{`"\q"`, "NEX-E-LEX-003"},
		{`"\x80"`, "NEX-E-LEX-003"},
		{`"\u{D800}"`, "NEX-E-LEX-003"},
		{`"\u{110000}"`, "NEX-E-LEX-003"},
		{`''`, "NEX-E-LEX-004"},
		{`'ab'`, "NEX-E-LEX-004"},
		{`'a`, "NEX-E-LEX-004"},
		{`0x`, "NEX-E-LEX-005"},
		{`0b102`, "NEX-E-LEX-005"},
		{`12q`, "NEX-E-LEX-005"},
		{`1e`, "NEX-E-LEX-005"},
		{`1.5u8`, "NEX-E-LEX-005"},
		{`/* a`, "NEX-E-LEX-006"},
	}
	for _, tt := range tests {
		_, d := lex(tt.src)
		all := d.All()
		if len(all) == 0 || all[0].Code != tt.code {
			var codes []string
			for _, x := range all {
				codes = append(codes, x.Code)
			}
			t.Errorf("Lex(%q): got %v, want %s", tt.src, codes, tt.code)
		}
	}
}

func TestDeterministic(t *testing.T) {
	src := "fn f(a: i32) -> i32 {\n    a * 2 + 1\n}\n"
	a, _ := lex(src)
	b, _ := lex(src)
	if len(a.Tokens) != len(b.Tokens) {
		t.Fatal("token counts differ")
	}
	for i := range a.Tokens {
		if a.Tokens[i] != b.Tokens[i] {
			t.Fatalf("token %d differs", i)
		}
	}
}

func TestWrappingOperators(t *testing.T) {
	r, diags := lex("a +% b -% c *% d\nx +%= 1\ny -%= 2\nz *%= 3\nr % s\n")
	if diags.Len() != 0 {
		t.Fatalf("unexpected diagnostics: %v", diags.All())
	}
	var got []string
	for _, tk := range r.Tokens {
		switch tk.Kind {
		case token.Ident, token.Int, token.Newline, token.EOF:
		default:
			got = append(got, tk.Kind.String())
		}
	}
	if want := "+% -% *% +%= -%= *%= %"; strings.Join(got, " ") != want {
		t.Fatalf("got %q, want %q", strings.Join(got, " "), want)
	}
}
