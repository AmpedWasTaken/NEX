package tests

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/ir/interp"
)

// TestInterpreterMatchesFixtures runs every run fixture in the IR
// interpreter and compares it with the expected native behavior (output,
// panic message and location). The interpreter is the reference used by
// the optimizer's differential tests, so it must agree with the native
// build on every fixture. Needs no clang.
func TestInterpreterMatchesFixtures(t *testing.T) {
	for _, path := range fixtures(t, "run") {
		path := path
		t.Run(strings.TrimSuffix(filepath.Base(path), ".nex"), func(t *testing.T) {
			spec := readSpec(t, path)
			u := checkFile(t, path)
			m, err := driver.Lower(u)
			if err != nil {
				t.Fatal(err)
			}
			res, err := interp.Run(m, interp.Options{Wrap: spec.wrap})
			if err != nil {
				t.Fatal(err)
			}
			if res.Output != spec.stdout {
				t.Errorf("output:\n%s\nwant:\n%s", res.Output, spec.stdout)
			}
			exit := 0
			if res.Panic != "" {
				exit = 101
			}
			if exit != spec.exit {
				t.Errorf("exit %d (panic %q), want %d", exit, res.Panic, spec.exit)
			}
			stderr := ""
			if res.Panic != "" {
				stderr = fmt.Sprintf("panic: %s\n  at %s:%d:%d\n", res.Panic, u.File.Name, res.Line, res.Column)
			}
			for _, s := range spec.stderr {
				if !strings.Contains(stderr, s) {
					t.Errorf("stderr %q does not contain %q", stderr, s)
				}
			}
		})
	}
}
