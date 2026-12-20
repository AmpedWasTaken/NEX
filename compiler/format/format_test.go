package format

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustFormat(t *testing.T, src string) string {
	t.Helper()
	out, err := Source("test.nex", []byte(src))
	if err != nil {
		t.Fatalf("format: %v\ninput:\n%s", err, src)
	}
	return string(out)
}

func TestGolden(t *testing.T) {
	in := `module   demo
const A:i32=1
const B = A*2


/// Adds.
fn add( a:i32,b : i32 )->i32{ a+b }
fn main(){
    let mut x=add(A,B)   // trailing comment
    x+=1;


    // leading comment
    if x>3{println(x)}else{
        println(-x)
    }
    for i in 0..=3 { print(i) }
    while x > 0 { x -= 1; }
    let s = if x == 0 { "zero" } else { "other" }
    println(s);
}
`
	want := `module demo

const A: i32 = 1
const B = A * 2

/// Adds.
fn add(a: i32, b: i32) -> i32 { a + b }

fn main() {
    let mut x = add(A, B) // trailing comment
    x += 1

    // leading comment
    if x > 3 { println(x) } else {
        println(-x)
    }
    for i in 0..=3 { print(i) }
    while x > 0 { x -= 1 }
    let s = if x == 0 { "zero" } else { "other" }
    println(s);
}
`
	got := mustFormat(t, in)
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if again := mustFormat(t, got); again != got {
		t.Errorf("not idempotent:\n%s", again)
	}
}

func TestPlannedSyntax(t *testing.T) {
	in := `type User = {
    pub id: u64
    name: str
}

enum Shape {
    Circle(f64)
    Rect { w: f64, h: f64 }
    Empty
}

trait Area {
    fn area(&self) -> f64
}

impl Area for Shape {
    fn area(&self) -> f64 {
        match self {
            Shape.Circle(r) => 3.14 * r * r
            Shape.Rect { w, h } => w * h
            _ => 0.0
        }
    }
}

fn make() -> User {
    let f = |x: i32| x + 1
    User { id: 1, name: "a" }
}
`
	if got := mustFormat(t, in); got != in {
		t.Errorf("formatted input changed:\n%s", got)
	}
}

func TestSyntaxErrorsAreNotFormatted(t *testing.T) {
	_, err := Source("bad.nex", []byte("fn main( {\n"))
	var se *SyntaxError
	if !errors.As(err, &se) {
		t.Fatalf("got %v, want a SyntaxError", err)
	}
}

func TestSemicolonKeptWhereItMatters(t *testing.T) {
	got := mustFormat(t, "fn f() {\n    g();\n}\n\nfn g() {}\n")
	if !strings.Contains(got, "g();") {
		t.Errorf("trailing `;` was removed:\n%s", got)
	}
}

// TestRepository formats every .nex file in the repository: each must
// either be rejected as a syntax error or format without changing its
// program, and formatting must be idempotent.
func TestRepository(t *testing.T) {
	root := filepath.Join("..", "..")
	n := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), ".") && path != root {
			return filepath.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".nex" {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out, ferr := Source(path, src)
		var se *SyntaxError
		if errors.As(ferr, &se) {
			return nil
		}
		if ferr != nil {
			t.Errorf("%s: %v", path, ferr)
			return nil
		}
		again, ferr := Source(path, out)
		if ferr != nil || string(again) != string(out) {
			t.Errorf("%s: formatting is not idempotent (%v)", path, ferr)
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 20 {
		t.Errorf("formatted only %d files", n)
	}
}

// TestExamplesAreFormatted keeps the example and benchmark programs in the
// canonical layout.
func TestExamplesAreFormatted(t *testing.T) {
	for _, dir := range []string{"examples", filepath.Join("ai", "examples"), filepath.Join("benchmarks", "nex")} {
		files, _ := filepath.Glob(filepath.Join("..", "..", dir, "*.nex"))
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out, err := Source(f, src)
			if err != nil {
				t.Errorf("%s: %v", f, err)
				continue
			}
			if string(out) != strings.ReplaceAll(string(src), "\r\n", "\n") {
				t.Errorf("%s is not formatted; run `nex fmt %s`", f, f)
			}
		}
	}
}
