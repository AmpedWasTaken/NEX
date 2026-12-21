package tests

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/ir"
	"github.com/AmpedWasTaken/NEX/compiler/ir/interp"
	"github.com/AmpedWasTaken/NEX/compiler/optimize"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// behavior runs a module in the reference interpreter and summarizes what
// a user can observe: output, panic message and panic location.
func behavior(t *testing.T, m *ir.Module, wrap bool) string {
	t.Helper()
	res, err := interp.Run(m, interp.Options{Wrap: wrap, MaxSteps: 50_000_000})
	var sv *interp.SafetyViolation
	if errors.As(err, &sv) {
		t.Fatalf("%v", err)
	}
	// Exhausting the step or call-depth budget is not observable program
	// behavior (a native build would run forever or overflow the stack), and
	// turning tail recursion into a loop legitimately trades one for the
	// other, so both compare equal.
	if errors.Is(err, interp.ErrStepLimit) || errors.Is(err, interp.ErrDepthLimit) {
		return "resource limit exceeded"
	}
	if err != nil {
		return "error: " + err.Error()
	}
	s := "output:\n" + res.Output
	if res.Panic != "" {
		s += fmt.Sprintf("\npanic: %s at %d:%d", res.Panic, res.Line, res.Column)
	}
	return s
}

// differential checks that every optimization level preserves the
// observable behavior of a program, that every pass leaves valid IR, and
// that no proof recorded in Safety bits is contradicted by execution.
func differential(t *testing.T, name string, src []byte, wrap bool) {
	t.Helper()
	u := driver.Check(source.NewFile(name, src))
	if u.Diags.HasErrors() {
		t.Fatalf("%s: %v", name, codesOf(u.Diags))
	}
	base, err := driver.Lower(u)
	if err != nil {
		t.Fatal(err)
	}
	want := behavior(t, base, wrap)
	if strings.Contains(want, "\npanic: ") {
		diffStats.panics++
	}
	diffStats.programs++
	for level := 1; level <= 3; level++ {
		m, err := driver.Lower(u)
		if err != nil {
			t.Fatal(err)
		}
		rep, err := optimize.Optimize(m, optimize.Options{Level: level, Wrap: wrap, Remarks: true})
		if err != nil {
			t.Fatalf("O%d: %v", level, err)
		}
		if level == 2 {
			diffStats.instrsBefore += rep.Before.Instructions
			diffStats.instrsAfter += rep.After.Instructions
			for _, k := range rep.Before.Checks {
				diffStats.checksBefore += k
			}
			for _, k := range rep.After.Checks {
				diffStats.checksAfter += k
			}
			for _, r := range rep.Remarks {
				if r.Kind == optimize.Applied {
					diffStats.applied[r.Code]++
				}
			}
		}
		if got := behavior(t, m, wrap); got != want {
			var b strings.Builder
			ir.WriteText(&b, m)
			t.Fatalf("O%d changes behavior of %s\n--- unoptimized:\n%s\n--- optimized:\n%s\n--- optimized IR:\n%s", level, name, want, got, b.String())
		}
	}
}

// diffStats summarizes what differential tests exercised (logged with -v).
var diffStats = struct {
	programs, panics          int
	instrsBefore, instrsAfter int
	checksBefore, checksAfter int
	applied                   map[string]int
}{applied: map[string]int{}}

func TestOptimizeFixtures(t *testing.T) {
	for _, path := range fixtures(t, "run") {
		path := path
		t.Run(strings.TrimSuffix(filepath.Base(path), ".nex"), func(t *testing.T) {
			spec := readSpec(t, path)
			u := checkFile(t, path)
			differential(t, u.File.Name, u.File.Content, spec.wrap)
		})
	}
}
