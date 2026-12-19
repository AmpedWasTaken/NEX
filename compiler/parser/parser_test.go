package parser

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

func parse(src string) (*ast.File, *diagnostics.Bag) {
	var d diagnostics.Bag
	f := ParseFile(source.NewFile("t.nex", []byte(src)), &d)
	return f, &d
}

func codes(d *diagnostics.Bag) []string {
	var out []string
	for _, x := range d.All() {
		out = append(out, x.Code)
	}
	return out
}

// sexpr renders an expression as an S-expression for compact assertions.
func sexpr(e ast.Expr) string {
	switch e := e.(type) {
	case nil:
		return "nil"
	case *ast.IdentExpr:
		return e.Name.Name
	case *ast.IntLit:
		return e.Text
	case *ast.FloatLit:
		return e.Text
	case *ast.StringLit:
		return e.Text
	case *ast.CharLit:
		return e.Text
	case *ast.BoolLit:
		return fmt.Sprint(e.Value)
	case *ast.UnitLit:
		return "()"
	case *ast.ParenExpr:
		return sexpr(e.X)
	case *ast.UnaryExpr:
		return fmt.Sprintf("(%s %s)", e.Op, sexpr(e.X))
	case *ast.RefExpr:
		if e.Mut {
			return "(&mut " + sexpr(e.X) + ")"
		}
		return "(& " + sexpr(e.X) + ")"
	case *ast.BinaryExpr:
		return fmt.Sprintf("(%s %s %s)", e.Op, sexpr(e.X), sexpr(e.Y))
	case *ast.CastExpr:
		return fmt.Sprintf("(as %s %s)", sexpr(e.X), typeString(e.Type))
	case *ast.RangeExpr:
		op := ".."
		if e.Inclusive {
			op = "..="
		}
		return fmt.Sprintf("(%s %s %s)", op, sexpr(e.Lo), sexpr(e.Hi))
	case *ast.CallExpr:
		parts := []string{"call", sexpr(e.Fun)}
		for _, a := range e.Args {
			parts = append(parts, sexpr(a))
		}
		return "(" + strings.Join(parts, " ") + ")"
	case *ast.FieldExpr:
		return fmt.Sprintf("(. %s %s)", sexpr(e.X), e.Name.Name)
	case *ast.IndexExpr:
		return fmt.Sprintf("(index %s %s)", sexpr(e.X), sexpr(e.Index))
	case *ast.TryExpr:
		return fmt.Sprintf("(? %s)", sexpr(e.X))
	case *ast.StructLit:
		parts := []string{"struct", sexpr(e.Type)}
		for _, f := range e.Fields {
			parts = append(parts, f.Name.Name+"="+sexpr(f.Value))
		}
		return "(" + strings.Join(parts, " ") + ")"
	case *ast.Block:
		var parts []string
		for _, s := range e.Stmts {
			parts = append(parts, stmtString(s))
		}
		if e.Tail != nil {
			parts = append(parts, "tail:"+sexpr(e.Tail))
		}
		return "{" + strings.Join(parts, "; ") + "}"
	case *ast.IfExpr:
		return fmt.Sprintf("(if %s %s %s)", sexpr(e.Cond), sexpr(e.Then), sexpr(e.Else))
	case *ast.ClosureExpr:
		var ps []string
		for _, p := range e.Params {
			ps = append(ps, p.Name.Name)
		}
		return fmt.Sprintf("(|%s| %s)", strings.Join(ps, ","), sexpr(e.Body))
	case *ast.ReturnExpr:
		return "(return " + sexpr(e.X) + ")"
	case *ast.BadExpr:
		return "BAD"
	}
	return fmt.Sprintf("<%T>", e)
}

func stmtString(s ast.Stmt) string {
	switch s := s.(type) {
	case *ast.LetStmt:
		return "let " + s.Name.Name + " = " + sexpr(s.Value)
	case *ast.AssignStmt:
		return sexpr(s.Target) + " " + s.Op.String() + " " + sexpr(s.Value)
	case *ast.ExprStmt:
		return sexpr(s.X)
	}
	return "?"
}

func typeString(t ast.TypeExpr) string {
	switch t := t.(type) {
	case *ast.NamedType:
		var p []string
		for _, id := range t.Path {
			p = append(p, id.Name)
		}
		s := strings.Join(p, ".")
		if len(t.Args) > 0 {
			var a []string
			for _, x := range t.Args {
				a = append(a, typeString(x))
			}
			s += "<" + strings.Join(a, ",") + ">"
		}
		return s
	case *ast.RefType:
		if t.Mut {
			return "&mut " + typeString(t.Elem)
		}
		return "&" + typeString(t.Elem)
	case *ast.TupleType:
		var a []string
		for _, x := range t.Elems {
			a = append(a, typeString(x))
		}
		return "(" + strings.Join(a, ",") + ")"
	}
	return fmt.Sprintf("<%T>", t)
}

// parseExpr parses `fn f() { <src> }` and returns the body's tail.
func parseExprSrc(t *testing.T, src string) string {
	t.Helper()
	f, d := parse("fn f() {\n" + src + "\n}\n")
	if d.Len() > 0 {
		t.Fatalf("parse %q: %v", src, codes(d))
	}
	return sexpr(f.Decls[0].(*ast.FnDecl).Body.Tail)
}

func TestPrecedence(t *testing.T) {
	tests := []struct{ src, want string }{
		{"1 + 2 * 3", "(+ 1 (* 2 3))"},
		{"1 * 2 + 3", "(+ (* 1 2) 3)"},
		{"a - b - c", "(- (- a b) c)"},
		{"a || b && c", "(|| a (&& b c))"},
		{"a == b && c < d", "(&& (== a b) (< c d))"},
		{"a & b == c", "(== (& a b) c)"},
		{"a | b ^ c & d", "(| a (^ b (& c d)))"},
		{"a << 1 + 2", "(<< a (+ 1 2))"},
		{"-a * b", "(* (- a) b)"},
		{"!a && b", "(&& (! a) b)"},
		{"-x as u32", "(as (- x) u32)"},
		{"a * b as i64", "(* a (as b i64))"},
		{"a as i64 + 1", "(+ (as a i64) 1)"},
		{"f(a)(b)", "(call (call f a) b)"},
		{"a.b.c(d)", "(call (. (. a b) c) d)"},
		{"x[i + 1]", "(index x (+ i 1))"},
		{"read(id)?", "(? (call read id))"},
		{"&mut x", "(&mut x)"},
		{"&&x", "(& (& x))"},
		{"0..n", "(.. 0 n)"},
		{"a + 1..=b * 2", "(..= (+ a 1) (* b 2))"},
		{"(a + b) * c", "(* (+ a b) c)"},
		{"String.from(\"Hello\")", "(call (. String from) \"Hello\")"},
		{"User { id: 1, name: n }", "(struct User id=1 name=n)"},
		{"|x| x + 1", "(|x| (+ x 1))"},
		{"|| 5", "(|| 5)"},
		{"a +\n b", "(+ a b)"},
		{"items\n    .len()", "(call (. items len))"},
		{"f(\n a,\n b\n)", "(call f a b)"},
	}
	for _, tt := range tests {
		if got := parseExprSrc(t, tt.src); got != tt.want {
			t.Errorf("%q\n got: %s\nwant: %s", tt.src, got, tt.want)
		}
	}
}

func TestStructLiteralNotInConditions(t *testing.T) {
	got := parseExprSrc(t, "if x == y { a } else { b }")
	if got != "(if (== x y) {tail:a} {tail:b})" {
		t.Errorf("got %s", got)
	}
	got = parseExprSrc(t, "if ok {\n    1\n}\nelse {\n    2\n}")
	if got != "(if ok {tail:1} {tail:2})" {
		t.Errorf("else on next line: got %s", got)
	}
}

func TestBlockTail(t *testing.T) {
	f, d := parse("fn f() -> i32 {\n    let a = 1\n    a + 1\n}\nfn g() {\n    h();\n}\n")
	if d.Len() > 0 {
		t.Fatal(codes(d))
	}
	if b := f.Decls[0].(*ast.FnDecl).Body; b.Tail == nil || len(b.Stmts) != 1 {
		t.Errorf("f: want 1 statement and a tail, got %s", sexpr(b))
	}
	if b := f.Decls[1].(*ast.FnDecl).Body; b.Tail != nil {
		t.Errorf("g: `;` should prevent a tail, got %s", sexpr(b))
	}
}

// specProgram uses every construct in the initial syntax proposal. The
// parser must accept all of it, even where the checker does not yet.
const specProgram = `module auth

use crypto.jwt
use database as db

/// A user account.
pub type User = {
    id: u64
    name: str
    active: bool
}

type Id = u64

pub enum Shape {
    Circle(f64)
    Rect { w: f64, h: f64 }
    Empty
}

trait Display {
    fn display(self) -> str
}

impl Display for User {
    fn display(self) -> str {
        self.name
    }
}

impl<T: Display + Clone> Wrapper<T> {
    pub fn get(&self) -> &T {
        &self.value
    }
}

const BUFFER_SIZE = 4096
const LIMIT: usize = BUFFER_SIZE * 2

fn add(a: i32, b: i32) -> i32 {
    a + b
}

fn identity<T>(value: T) -> T {
    value
}

fn read_user(id: u64) -> Result<User, Error> {
    let user = database.get(id)?
    Ok(user)
}

fn inspect(value: &String) {
    println(value)
}

fn shapes(s: Shape) -> f64 {
    match s {
        Shape.Circle(r) => 3.14 * r * r
        Shape.Rect { w, h } => w * h
        Shape.Empty | _ => 0.0
    }
}

fn main() {
    let name = "NEX"
    let mut count: i32 = 0
    count += 1
    let message = String.from("Hello")
    consume(message)
    let tasks = parallel.map(items, |item| {
        process(item)
    })
    println(tasks)
    for i in 0..10 {
        if i % 2 == 0 { continue }
    }
    while count < 10 {
        count = count + 1
    }
    let v = loop {
        break 5
    }
    let arr = [1, 2, 3]
    let first = arr[0]
    unsafe {
        poke(1)
    }
    match result {
        Ok(value) => println(value)
        Err(error) => println(error)
    }
}
`

func TestParsesSpecProgram(t *testing.T) {
	f, d := parse(specProgram)
	for _, x := range d.All() {
		x.WriteText(testWriter{t})
	}
	if d.Len() > 0 {
		t.Fatalf("spec program: %d diagnostics", d.Len())
	}
	if f.Module == nil || f.Module.Path[0].Name != "auth" {
		t.Error("module declaration not recorded")
	}
	var kinds []string
	for _, decl := range f.Decls {
		kinds = append(kinds, strings.TrimPrefix(fmt.Sprintf("%T", decl), "*ast."))
	}
	want := "UseDecl UseDecl TypeDecl TypeDecl EnumDecl TraitDecl ImplDecl ImplDecl ConstDecl ConstDecl FnDecl FnDecl FnDecl FnDecl FnDecl FnDecl"
	if got := strings.Join(kinds, " "); got != want {
		t.Errorf("decls:\n got: %s\nwant: %s", got, want)
	}
	user := f.Decls[2].(*ast.TypeDecl)
	if user.Doc != "A user account." || !user.Pub {
		t.Errorf("User doc %q pub %v", user.Doc, user.Pub)
	}
	if st, ok := user.Type.(*ast.StructType); !ok || len(st.Fields) != 3 {
		t.Errorf("User struct fields not parsed")
	}
	shape := f.Decls[4].(*ast.EnumDecl)
	if len(shape.Variants) != 3 || !shape.Variants[1].Struct || len(shape.Variants[0].Tuple) != 1 {
		t.Errorf("enum variants not parsed correctly")
	}
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) {
	w.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

func TestErrorCodes(t *testing.T) {
	tests := []struct{ name, src, code string }{
		{"missing name", "fn main() {\n    let = 5\n}\n", "NEX-E-PARSE-001"},
		{"two statements", "fn main() {\n    let a = 1 let b = 2\n}\n", "NEX-E-PARSE-002"},
		{"chained comparison", "fn f() -> bool {\n    a < b < c\n}\n", "NEX-E-PARSE-003"},
		{"assign to expression", "fn f() {\n    x + 1 = 2\n}\n", "NEX-E-PARSE-004"},
		{"assign to literal", "fn f() {\n    1 = 2\n}\n", "NEX-E-PARSE-004"},
		{"late module", "fn f() {}\nmodule m\n", "NEX-E-PARSE-005"},
		{"reserved keyword", "fn f() {\n    async\n}\n", "NEX-E-PARSE-001"},
		{"brace on next line", "fn f()\n{\n}\n", "NEX-E-PARSE-001"},
		{"bad top level", "let x = 1\n", "NEX-E-PARSE-001"},
	}
	for _, tt := range tests {
		_, d := parse(tt.src)
		got := codes(d)
		if len(got) == 0 || got[0] != tt.code {
			t.Errorf("%s: got %v, want %s first", tt.name, got, tt.code)
		}
	}
}

func TestRecovery(t *testing.T) {
	src := `fn a() {
    let = 1
    let ok = 2
}

fn b( {
}

fn c() {
    let x = )
    let y = 3 3
}

fn d() -> i32 {
    42
}
`
	f, d := parse(src)
	if d.ErrorCount() < 3 {
		t.Errorf("want at least 3 errors (one per broken function), got %v", codes(d))
	}
	var names []string
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FnDecl); ok {
			names = append(names, fn.Name.Name)
		}
	}
	if !strings.Contains(strings.Join(names, ","), "d") {
		t.Errorf("parser did not recover to parse fn d; got %v", names)
	}
	last := f.Decls[len(f.Decls)-1].(*ast.FnDecl)
	if last.Name.Name != "d" || last.Body == nil || sexpr(last.Body.Tail) != "42" {
		t.Errorf("fn d not parsed intact")
	}
}

func TestSpans(t *testing.T) {
	src := "fn add(a: i32, b: i32) -> i32 {\n    a + b\n}\n"
	f, _ := parse(src)
	fn := f.Decls[0].(*ast.FnDecl)
	file := source.NewFile("t.nex", []byte(src))
	if got := file.Text(fn.Sp); got != strings.TrimSuffix(src, "\n") {
		t.Errorf("fn span text = %q", got)
	}
	tail := fn.Body.Tail.(*ast.BinaryExpr)
	if got := file.Text(tail.Sp); got != "a + b" {
		t.Errorf("tail span text = %q", got)
	}
	if got := file.Text(tail.OpSpan); got != "+" {
		t.Errorf("op span text = %q", got)
	}
}

func TestASTJSON(t *testing.T) {
	src := "fn main() {\n    println(\"hi\")\n}\n"
	file := source.NewFile("t.nex", []byte(src))
	var d diagnostics.Bag
	f := ParseFile(file, &d)
	data, err := json.Marshal(ast.ToJSON(file, f))
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{`"node":"File"`, `"node":"FnDecl"`, `"node":"CallExpr"`, `"value":"hi"`, `"line":2`} {
		if !strings.Contains(s, want) {
			t.Errorf("AST JSON missing %s", want)
		}
	}
}
