package tests

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/backend/toolchain"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/internal/docgen"
)

// Documentation code blocks are compiled by this test. A fenced block whose
// info string starts with "nex" must use one of these forms (see
// docs/specification/compatibility.md):
//
//	```nex                  a complete file; must check with no diagnostics.
//	                        If the block is followed by an ```output block,
//	                        the program is built and run and its standard
//	                        output must match.
//	```nex fragment         statements; wrapped in a function and checked;
//	                        errors fail the test, warnings are allowed.
//	```nex error=CODE       must report CODE.
//	```nex unsupported      must parse without syntax errors and be rejected
//	                        only with NEX-E-UNSUP-001. When the feature is
//	                        implemented this test fails, forcing the page to
//	                        be updated.
//	```nex planned          proposed syntax that the parser may not accept
//	                        yet; not compiled.

type docBlock struct {
	file   string
	line   int
	info   string
	code   string
	output *string
}

func repoRoot() string { return ".." }

func docBlocks(t *testing.T) []docBlock {
	t.Helper()
	var blocks []docBlock
	root := repoRoot()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (strings.HasPrefix(d.Name(), ".") && p != root || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		blocks = append(blocks, parseBlocks(p, string(data))...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return blocks
}

func parseBlocks(file, text string) []docBlock {
	var out []docBlock
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		l := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(l, "```") {
			continue
		}
		info := strings.TrimSpace(strings.TrimPrefix(l, "```"))
		start := i
		var body []string
		for i++; i < len(lines) && strings.TrimSpace(lines[i]) != "```"; i++ {
			body = append(body, lines[i])
		}
		if info != "nex" && !strings.HasPrefix(info, "nex ") {
			continue
		}
		b := docBlock{file: file, line: start + 1, info: info, code: strings.Join(body, "\n") + "\n"}
		// An ```output block may follow, separated only by blank lines.
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
			j++
		}
		if j < len(lines) && strings.TrimSpace(lines[j]) == "```output" {
			var outLines []string
			for j++; j < len(lines) && strings.TrimSpace(lines[j]) != "```"; j++ {
				outLines = append(outLines, lines[j])
			}
			s := strings.Join(outLines, "\n") + "\n"
			b.output = &s
		}
		out = append(out, b)
	}
	return out
}

func TestDocExamples(t *testing.T) {
	blocks := docBlocks(t)
	if len(blocks) < 20 {
		t.Fatalf("found only %d NEX code blocks in the documentation", len(blocks))
	}
	_, clangErr := toolchain.Find()
	dir := t.TempDir()
	counts := map[string]int{}
	for n, b := range blocks {
		b := b
		name := filepath.ToSlash(b.file) + ":" + strconv.Itoa(b.line)
		mode, arg, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(b.info, "nex")), "=")
		counts[mode]++
		t.Run(name, func(t *testing.T) {
			switch mode {
			case "planned":
				return
			case "":
				u := driver.Check(source.NewFile(name, []byte(b.code)))
				if u.Diags.Len() != 0 {
					t.Fatalf("example has diagnostics: %v\n%s", codesOf(u.Diags), b.code)
				}
				if b.output == nil {
					return
				}
				if clangErr != nil {
					t.Skip("clang not found")
				}
				exe := filepath.Join(dir, "doc"+strconv.Itoa(n))
				if filepath.Separator == '\\' {
					exe += ".exe"
				}
				if _, err := driver.Build(u, driver.BuildOptions{Output: exe}); err != nil {
					t.Fatalf("build: %v", err)
				}
				var stdout bytes.Buffer
				cmd := exec.Command(exe)
				cmd.Stdout = &stdout
				if err := cmd.Run(); err != nil {
					var ee *exec.ExitError
					if !errors.As(err, &ee) {
						t.Fatal(err)
					}
				}
				if stdout.String() != *b.output {
					t.Errorf("output:\n%s\nwant:\n%s", stdout.String(), *b.output)
				}
			case "fragment":
				src := "fn __fragment() {\n" + b.code + "}\n"
				u := driver.Check(source.NewFile(name, []byte(src)))
				if u.Diags.HasErrors() {
					t.Fatalf("fragment has errors: %v\n%s", codesOf(u.Diags), b.code)
				}
			case "error":
				u := driver.Check(source.NewFile(name, []byte(b.code)))
				for _, d := range u.Diags.All() {
					if d.Code == arg {
						return
					}
				}
				t.Fatalf("example does not report %s; got %v\n%s", arg, codesOf(u.Diags), b.code)
			case "unsupported":
				u := driver.Check(source.NewFile(name, []byte(b.code)))
				if !u.Diags.HasErrors() {
					t.Fatalf("example compiles now: the feature seems implemented; update this page\n%s", b.code)
				}
				for _, d := range u.Diags.All() {
					if d.Code != "NEX-E-UNSUP-001" && d.Severity == "error" {
						t.Fatalf("example has %s, want only NEX-E-UNSUP-001\n%s", d.Code, b.code)
					}
				}
			default:
				t.Fatalf("unknown code block info string %q", b.info)
			}
		})
	}
	t.Logf("documentation blocks by kind: %v", counts)
}

// TestGeneratedDocsUpToDate fails when a generated document differs from
// what `go run ./scripts/gendocs` would write.
func TestGeneratedDocsUpToDate(t *testing.T) {
	for _, f := range docgen.Files() {
		data, err := os.ReadFile(filepath.Join(repoRoot(), f.Path))
		if err != nil {
			t.Fatalf("%s: %v (run `go run ./scripts/gendocs`)", f.Path, err)
		}
		if strings.ReplaceAll(string(data), "\r\n", "\n") != f.Content {
			t.Errorf("%s is out of date; run `go run ./scripts/gendocs`", f.Path)
		}
	}
}
