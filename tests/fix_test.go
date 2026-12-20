package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// applyFixes applies the first fix of every diagnostic with the given code
// (all codes if code is empty) whose applicability is allowed.
func applyFixes(t *testing.T, src, code string, maybe bool) (string, *driver.Unit) {
	t.Helper()
	u := driver.Check(source.NewFile("fix.nex", []byte(src)))
	var edits []diagnostics.Edit
	for _, d := range u.Diags.All() {
		if code != "" && d.Code != code {
			continue
		}
		for _, f := range d.Fixes {
			if f.Applicability == diagnostics.Always || maybe {
				edits = append(edits, f.Edits...)
				break
			}
		}
	}
	out, _, err := diagnostics.Apply([]byte(src), edits)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), u
}

func TestFixes(t *testing.T) {
	cases := []struct {
		name, code, in, want string
		maybe                bool
	}{
		{"add mut to let", "NEX-E-MUT-001",
			"fn main() {\n    let x = 1\n    x += 1\n    println(x)\n}\n",
			"fn main() {\n    let mut x = 1\n    x += 1\n    println(x)\n}\n", false},
		{"add mut to parameter", "NEX-E-MUT-001",
			"fn f(n: i32) -> i32 {\n    n = n + 1\n    n\n}\n",
			"fn f(mut n: i32) -> i32 {\n    n = n + 1\n    n\n}\n", false},
		{"remove needless mut", "NEX-W-MUT-001",
			"fn main() {\n    let mut x = 1\n    println(x)\n}\n",
			"fn main() {\n    let x = 1\n    println(x)\n}\n", false},
		{"prefix unused", "NEX-W-NAME-001",
			"fn main() {\n    let x = 1\n}\n",
			"fn main() {\n    let _x = 1\n}\n", false},
		{"brace on next line", "NEX-E-PARSE-001",
			"fn main()\n{\n    println(1)\n}\n",
			"fn main() {\n    println(1)\n}\n", false},
		{"typo in name", "NEX-E-NAME-001",
			"fn main() {\n    let count = 1\n    println(cout)\n}\n",
			"fn main() {\n    let count = 1\n    println(count)\n}\n", true},
		{"unknown type", "NEX-E-NAME-003",
			"fn f(x: int) -> int {\n    x\n}\n",
			"fn f(x: i32) -> i32 {\n    x\n}\n", true},
		{"cast simple expression", "NEX-E-TYPE-001",
			"fn f(a: i32) -> i64 {\n    a\n}\n",
			"fn f(a: i32) -> i64 {\n    a as i64\n}\n", true},
		{"cast compound expression", "NEX-E-TYPE-001",
			"fn f(a: i32, b: i32) -> i64 {\n    a + b\n}\n",
			"fn f(a: i32, b: i32) -> i64 {\n    (a + b) as i64\n}\n", true},
		{"wide literal", "NEX-E-TYPE-006",
			"fn main() {\n    println(3000000000)\n}\n",
			"fn main() {\n    println(3000000000i64)\n}\n", true},
		{"equality as assignment", "NEX-E-TYPE-005",
			"fn main() {\n    let mut x = 1\n    x == 2\n    println(x)\n}\n",
			"fn main() {\n    let mut x = 1\n    x = 2\n    println(x)\n}\n", true},
		{"missing result type", "NEX-E-TYPE-005",
			"fn five() {\n    5\n}\n",
			"fn five() -> i32 {\n    5\n}\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, u := applyFixes(t, c.in, c.code, c.maybe)
			if got != c.want {
				t.Fatalf("got:\n%s\nwant:\n%s\ndiagnostics: %v", got, c.want, codesOf(u.Diags))
			}
			after := driver.Check(source.NewFile("fixed.nex", []byte(got)))
			for _, d := range after.Diags.All() {
				if d.Code == c.code {
					t.Errorf("after the fix, %s is still reported: %s", c.code, d.Message)
				}
			}
		})
	}
}

// TestAlwaysFixesAreSafe applies every "always" fix in the check fixtures
// and requires that no new error code appears and that the number of
// errors does not grow.
func TestAlwaysFixesAreSafe(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "check", "*.nex"))
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		got, before := applyFixes(t, string(src), "", false)
		if got == string(src) {
			continue
		}
		after := driver.Check(source.NewFile(path, []byte(got)))
		if after.Diags.ErrorCount() > before.Diags.ErrorCount() {
			t.Errorf("%s: always-fixes increased errors from %d to %d: %v", path,
				before.Diags.ErrorCount(), after.Diags.ErrorCount(), codesOf(after.Diags))
		}
		old := map[string]bool{}
		for _, c := range codesOf(before.Diags) {
			old[c] = true
		}
		for _, d := range after.Diags.All() {
			if d.Severity == diagnostics.Error && !old[d.Code] {
				t.Errorf("%s: always-fixes introduced %s: %s", path, d.Code, d.Message)
			}
		}
	}
}
