package tests

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/backend/toolchain"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
)

// TestExamples checks that every program in examples/ and ai/examples/
// compiles without any diagnostic and, when a .out file sits next to it and
// clang is available, prints exactly that output.
func TestExamples(t *testing.T) {
	var files []string
	for _, dir := range []string{"examples", filepath.Join("ai", "examples")} {
		m, err := filepath.Glob(filepath.Join(repoRoot(), dir, "*.nex"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Fatal("no example programs found")
	}
	_, clangErr := toolchain.Find()
	dir := t.TempDir()
	for i, path := range files {
		path := path
		exe := filepath.Join(dir, "example"+string(rune('a'+i)))
		if filepath.Separator == '\\' {
			exe += ".exe"
		}
		t.Run(filepath.ToSlash(path), func(t *testing.T) {
			u := checkFile(t, path)
			if u.Diags.Len() != 0 {
				t.Fatalf("diagnostics: %v", codesOf(u.Diags))
			}
			want, err := os.ReadFile(strings.TrimSuffix(path, ".nex") + ".out")
			if os.IsNotExist(err) {
				return
			} else if err != nil {
				t.Fatal(err)
			}
			if clangErr != nil {
				t.Skip("clang not found")
			}
			if _, err := driver.Build(u, driver.BuildOptions{Output: exe, OptLevel: 2}); err != nil {
				t.Fatalf("build: %v", err)
			}
			var stdout bytes.Buffer
			cmd := exec.Command(exe)
			cmd.Stdout = &stdout
			if err := cmd.Run(); err != nil {
				t.Fatalf("run: %v", err)
			}
			if got, w := stdout.String(), strings.ReplaceAll(string(want), "\r\n", "\n"); got != w {
				t.Errorf("output:\n%s\nwant:\n%s", got, w)
			}
		})
	}
}
