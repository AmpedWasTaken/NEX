// Package tests holds the end-to-end compiler test suite.
//
//   - testdata/check/*.nex: diagnostic tests. A comment `//~ CODE [CODE...]`
//     on a line declares the diagnostics expected on that line. The test
//     fails on any missing or unexpected diagnostic (errors and warnings).
//   - testdata/run/*.nex: programs that are built with clang at -O0 and -O2
//     and run. Expected standard output is in the matching .out file. Header
//     comments `// exit: N` and `// stderr: text` set the expected exit status
//     and required substrings of standard error.
//
// Run tests are skipped when clang is not installed; everything else needs
// only Go.
package tests

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/backend/llvm"
	"github.com/AmpedWasTaken/NEX/compiler/backend/toolchain"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

func fixtures(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", dir, "*.nex"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures in testdata/%s", dir)
	}
	sort.Strings(files)
	return files
}

func checkFile(t *testing.T, path string) *driver.Unit {
	t.Helper()
	f, err := driver.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return driver.Check(f)
}

// expectations parses `//~ CODE...` annotations: line -> sorted codes.
func expectations(src string) map[int][]string {
	out := map[int][]string{}
	for i, line := range strings.Split(src, "\n") {
		idx := strings.Index(line, "//~")
		if idx < 0 {
			continue
		}
		for _, code := range strings.Fields(line[idx+3:]) {
			out[i+1] = append(out[i+1], code)
		}
		sort.Strings(out[i+1])
	}
	return out
}

var exercised = map[string]bool{}

func TestCheckFixtures(t *testing.T) {
	for _, path := range fixtures(t, "check") {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			u := checkFile(t, path)
			want := expectations(string(u.File.Content))
			got := map[int][]string{}
			for _, d := range u.Diags.All() {
				line := u.File.Position(d.Span.Start).Line
				got[line] = append(got[line], d.Code)
				exercised[d.Code] = true
			}
			lines := map[int]bool{}
			for l := range want {
				lines[l] = true
			}
			for l := range got {
				lines[l] = true
				sort.Strings(got[l])
			}
			var sorted []int
			for l := range lines {
				sorted = append(sorted, l)
			}
			sort.Ints(sorted)
			for _, l := range sorted {
				if strings.Join(got[l], " ") != strings.Join(want[l], " ") {
					t.Errorf("line %d: got %v, want %v", l, got[l], want[l])
					for _, d := range u.Diags.All() {
						if u.File.Position(d.Span.Start).Line == l {
							var b bytes.Buffer
							d.WriteText(&b)
							t.Log(b.String())
						}
					}
				}
			}
		})
	}
}

// TestRegistryExamples checks the example programs attached to every
// diagnostic code, which `nex explain` and ai/COMPILER_ERRORS.md show.
func TestRegistryExamples(t *testing.T) {
	for _, info := range diagnostics.Codes() {
		info := info
		t.Run(info.Code, func(t *testing.T) {
			if info.Bad != "" {
				u := driver.Check(source.NewFile("bad.nex", []byte(info.Bad)))
				found := false
				for _, d := range u.Diags.All() {
					if d.Code == info.Code {
						found = true
					}
				}
				if !found {
					t.Errorf("bad example does not produce %s; got %v", info.Code, codesOf(u.Diags))
				}
				exercised[info.Code] = true
			}
			if info.Good != "" {
				u := driver.Check(source.NewFile("good.nex", []byte(info.Good)))
				if u.Diags.Len() != 0 {
					t.Errorf("good example has diagnostics: %v", codesOf(u.Diags))
				}
			}
		})
	}
}

func codesOf(b *diagnostics.Bag) []string {
	var out []string
	for _, d := range b.All() {
		out = append(out, d.Code)
	}
	return out
}

func TestMissingMain(t *testing.T) {
	u := driver.Check(source.NewFile("lib.nex", []byte("fn helper() {}\n")))
	if _, err := driver.Build(u, driver.BuildOptions{}); err == nil {
		t.Fatal("building a file without main succeeded")
	}
	if got := codesOf(u.Diags); len(got) != 1 || got[0] != "NEX-E-NAME-004" {
		t.Fatalf("got %v, want [NEX-E-NAME-004]", got)
	}
	exercised["NEX-E-NAME-004"] = true
}

// TestAllCodesExercised runs last (Go runs tests in source order) and
// checks that every registered code is produced by some test.
func TestAllCodesExercised(t *testing.T) {
	exempt := map[string]string{
		"NEX-E-BUILD-001": "needs a machine without clang",
		"NEX-E-BUILD-002": "needs a broken clang installation",
	}
	for _, info := range diagnostics.Codes() {
		if _, ok := exempt[info.Code]; ok || info.Retired {
			continue
		}
		if !exercised[info.Code] {
			t.Errorf("%s (%s) is not produced by any test", info.Code, info.Title)
		}
	}
}

// TestLowerAndEmit lowers every run fixture to IR and LLVM text. It needs
// no clang, so code generation is covered even where clang is missing.
func TestLowerAndEmit(t *testing.T) {
	for _, path := range fixtures(t, "run") {
		u := checkFile(t, path)
		if u.Diags.HasErrors() {
			t.Errorf("%s: %v", path, codesOf(u.Diags))
			continue
		}
		m, err := driver.Lower(u)
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		text, err := llvm.Emit(m, llvm.Options{})
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if !strings.Contains(text, "define void @"+llvm.EntrySymbol+"()") {
			t.Errorf("%s: missing entry wrapper", path)
		}
	}
}

type runSpec struct {
	exit   int
	wrap   bool // `// overflow: wrap`: build with --overflow wrap
	stderr []string
	stdout string
}

func readSpec(t *testing.T, path string) runSpec {
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s runSpec
	for _, line := range strings.Split(string(src), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "//") {
			break
		}
		body := strings.TrimSpace(strings.TrimPrefix(line, "//"))
		if v, ok := strings.CutPrefix(body, "exit:"); ok {
			s.exit, _ = strconv.Atoi(strings.TrimSpace(v))
		} else if v, ok := strings.CutPrefix(body, "overflow:"); ok {
			s.wrap = strings.TrimSpace(v) == "wrap"
		} else if v, ok := strings.CutPrefix(body, "stderr:"); ok {
			s.stderr = append(s.stderr, strings.TrimSpace(v))
		}
	}
	out, err := os.ReadFile(strings.TrimSuffix(path, ".nex") + ".out")
	if err != nil {
		t.Fatal(err)
	}
	s.stdout = strings.ReplaceAll(string(out), "\r\n", "\n")
	return s
}

func TestRunFixtures(t *testing.T) {
	if _, err := toolchain.Find(); err != nil {
		t.Skip("clang not found; install LLVM or set NEX_CLANG to run native tests")
	}
	dir := t.TempDir()
	for _, path := range fixtures(t, "run") {
		for _, opt := range []int{0, 1, 2, 3} {
			path, opt := path, opt
			name := fmt.Sprintf("%s/O%d", strings.TrimSuffix(filepath.Base(path), ".nex"), opt)
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				spec := readSpec(t, path)
				u := checkFile(t, path)
				exe := filepath.Join(dir, strings.ReplaceAll(name, "/", "_"))
				if filepath.Separator == '\\' {
					exe += ".exe"
				}
				if _, err := driver.Build(u, driver.BuildOptions{Output: exe, OptLevel: opt, WrapOverflow: spec.wrap}); err != nil {
					t.Fatalf("build: %v %v", err, codesOf(u.Diags))
				}
				var stdout, stderr bytes.Buffer
				cmd := exec.Command(exe)
				cmd.Stdout, cmd.Stderr = &stdout, &stderr
				code := 0
				if err := cmd.Run(); err != nil {
					var ee *exec.ExitError
					if !errors.As(err, &ee) {
						t.Fatal(err)
					}
					code = ee.ExitCode()
				}
				if code != spec.exit {
					t.Errorf("exit status %d, want %d; stderr:\n%s", code, spec.exit, stderr.String())
				}
				if got := stdout.String(); got != spec.stdout {
					t.Errorf("stdout:\n%s\nwant:\n%s", got, spec.stdout)
				}
				for _, s := range spec.stderr {
					if !strings.Contains(stderr.String(), s) {
						t.Errorf("stderr %q does not contain %q", stderr.String(), s)
					}
				}
			})
		}
	}
}

// TestLargeOutput checks that output larger than the runtime's buffer is
// written completely and in order, and that it is flushed before a panic.
func TestLargeOutput(t *testing.T) {
	if _, err := toolchain.Find(); err != nil {
		t.Skip("clang not found")
	}
	const n = 150000
	src := fmt.Sprintf("fn main() {\n    for i in 0..%d {\n        print(i)\n        print(\" \")\n        println(-i * 3)\n    }\n    print(\"end\")\n    let z: i64 = %d - %d\n    println(1 / z)\n}\n", n, n, n)
	u := driver.Check(source.NewFile("big.nex", []byte(src)))
	if u.Diags.HasErrors() {
		t.Fatal(codesOf(u.Diags))
	}
	exe := filepath.Join(t.TempDir(), "big")
	if filepath.Separator == '\\' {
		exe += ".exe"
	}
	if _, err := driver.Build(u, driver.BuildOptions{Output: exe, OptLevel: 2}); err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&want, "%d %d\n", i, -i*3)
	}
	want.WriteString("end")
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(exe)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 101 {
		t.Fatalf("want exit 101 from the division by zero, got %v", err)
	}
	if got := stdout.String(); got != want.String() {
		t.Fatalf("output differs: got %d bytes, want %d", len(got), want.Len())
	}
	if !strings.Contains(stderr.String(), "division by zero") {
		t.Fatalf("stderr: %s", stderr.String())
	}
}
