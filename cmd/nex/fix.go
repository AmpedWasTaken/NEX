package main

import (
	"bytes"
	"fmt"
	"os"

	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// maxFixRounds bounds the check-and-fix loop; each round applies the fixes
// of one check, and later rounds handle what the earlier ones uncovered.
const maxFixRounds = 10

type appliedFix struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}

type fixResult struct {
	File      string       `json:"file"`
	Changed   bool         `json:"changed"`
	Applied   []appliedFix `json:"applied"`
	Remaining summary      `json:"remaining"`
	Content   *string      `json:"content,omitempty"` // with --dry-run
	fixed     []byte
}

// fixContent repeatedly checks content and applies the fixes allowed by
// all (Maybe as well as Always fixes) until nothing more applies.
func fixContent(name string, content []byte, all bool) fixResult {
	res := fixResult{File: name, Applied: []appliedFix{}}
	seen := map[string]bool{string(content): true}
	cur := content
	for round := 0; round < maxFixRounds; round++ {
		f := source.NewFile(name, cur)
		u := driver.Check(f)
		var edits []diagnostics.Edit
		var fixes []appliedFix
		for _, d := range u.Diags.All() {
			for _, fx := range d.Fixes {
				if fx.Applicability != diagnostics.Always && !all {
					continue
				}
				p := f.Position(d.Span.Start)
				edits = append(edits, fx.Edits...)
				fixes = append(fixes, appliedFix{Code: d.Code, Message: fx.Message, Line: p.Line, Column: p.Column})
				break // one fix per diagnostic
			}
		}
		if len(edits) == 0 {
			break
		}
		next, n, err := diagnostics.Apply(cur, edits)
		if err != nil || n == 0 || seen[string(next)] {
			break
		}
		seen[string(next)] = true
		cur = next
		res.Applied = append(res.Applied, fixes...)
	}
	u := driver.Check(source.NewFile(name, cur))
	res.Remaining = summary{Errors: u.Diags.ErrorCount(), Warnings: u.Diags.WarningCount(), Files: 1}
	res.Changed = !bytes.Equal(cur, content)
	res.fixed = cur
	return res
}

func (c *cli) fix(args []string) int {
	fs := newFlags("fix", c.stderr)
	all := fs.Bool("all", false, "also apply fixes that need review (typo guesses, conversions)")
	dry := fs.Bool("dry-run", false, "do not write files; with --json, include the fixed content")
	asJSON := fs.Bool("json", false, "machine-readable output")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) == 0 {
		pos = []string{"."}
	}
	var files []string
	for _, p := range pos {
		fl, err := driver.CollectFiles(p)
		if err != nil {
			fmt.Fprintf(c.stderr, "nex fix: %v\n", err)
			return 2
		}
		files = append(files, fl...)
	}
	var results []fixResult
	errorsLeft := 0
	for _, path := range files {
		f, err := driver.LoadFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "nex fix: %v\n", err)
			return 2
		}
		r := fixContent(f.Name, f.Content, *all)
		if r.Changed && !*dry {
			if err := os.WriteFile(path, r.fixed, 0o644); err != nil {
				fmt.Fprintf(c.stderr, "nex fix: %v\n", err)
				return 2
			}
		}
		if *dry && *asJSON {
			s := string(r.fixed)
			r.Content = &s
		}
		errorsLeft += r.Remaining.Errors
		results = append(results, r)
	}
	if *asJSON {
		out := header()
		out["files"] = results
		out["written"] = !*dry
		c.writeJSON(out)
	} else {
		verb := "fixed"
		if *dry {
			verb = "would fix"
		}
		for _, r := range results {
			for _, a := range r.Applied {
				fmt.Fprintf(c.stdout, "%s:%d:%d: %s %s: %s\n", r.File, a.Line, a.Column, verb, a.Code, a.Message)
			}
			if r.Remaining.Errors > 0 || r.Remaining.Warnings > 0 {
				fmt.Fprintf(c.stdout, "%s: %d error(s), %d warning(s) remain; run `nex check %s`\n", r.File, r.Remaining.Errors, r.Remaining.Warnings, r.File)
			}
		}
		if *dry && len(results) == 1 && results[0].Changed {
			fmt.Fprint(c.stdout, "--- fixed content ---\n", string(results[0].fixed))
		}
	}
	if errorsLeft > 0 {
		return 1
	}
	return 0
}
