package main

import (
	"fmt"
	"strings"

	"github.com/AmpedWasTaken/NEX/ai"
	"github.com/AmpedWasTaken/NEX/compiler/diagnostics"
	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/internal/version"
)

// brief renders a diagnostic on one line, for compact output:
//
//	main.nex:3:13: error NEX-E-NAME-001: unknown name `cout`; help: did you mean `count`? [fix]
func brief(d *diagnostics.Diagnostic) string {
	var b strings.Builder
	if d.File != nil {
		p := d.File.Position(d.Span.Start)
		fmt.Fprintf(&b, "%s:%d:%d: ", d.File.Name, p.Line, p.Column)
	}
	fmt.Fprintf(&b, "%s %s: %s", d.Severity, d.Code, d.Message)
	for _, h := range d.Help {
		fmt.Fprintf(&b, "; help: %s", h)
	}
	for _, f := range d.Fixes {
		fmt.Fprintf(&b, " [fix(%s): %s]", f.Applicability, f.Message)
	}
	return b.String()
}

type contextFile struct {
	File        string       `json:"file"`
	Module      string       `json:"module"`
	Errors      int          `json:"errors"`
	Warnings    int          `json:"warnings"`
	Symbols     []jsonSymbol `json:"symbols"`
	Diagnostics []string     `json:"diagnostics"`
}

// contextCmd implements `nex context`: a compact description of a project
// for an AI model's context window.
func (c *cli) contextCmd(args []string) int {
	fs := newFlags("context", c.stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	noRef := fs.Bool("no-reference", false, "leave out the language quick reference")
	pos, _, err := parseFlags(fs, args)
	if err != nil {
		return 2
	}
	if len(pos) == 0 {
		pos = []string{"."}
	}
	var files []contextFile
	errs, warns := 0, 0
	for _, p := range pos {
		paths, err := driver.CollectFiles(p)
		if err != nil {
			fmt.Fprintf(c.stderr, "nex context: %v\n", err)
			return 2
		}
		for _, path := range paths {
			f, err := driver.LoadFile(path)
			if err != nil {
				fmt.Fprintf(c.stderr, "nex context: %v\n", err)
				return 2
			}
			u := driver.Check(f)
			cf := contextFile{File: f.Name, Module: u.Info.Module, Errors: u.Diags.ErrorCount(),
				Warnings: u.Diags.WarningCount(), Symbols: symbolsOf(u), Diagnostics: []string{}}
			for _, d := range u.Diags.All() {
				cf.Diagnostics = append(cf.Diagnostics, brief(d))
			}
			errs += cf.Errors
			warns += cf.Warnings
			files = append(files, cf)
		}
	}
	if *asJSON {
		out := header()
		out["files"] = files
		out["summary"] = summary{Errors: errs, Warnings: warns, Files: len(files)}
		if !*noRef {
			out["reference"] = ai.QuickReference
		}
		c.writeJSON(out)
		return 0
	}
	w := c.stdout
	fmt.Fprintf(w, "# NEX project context\n\nNEX %s (language %s). %d file(s), %d error(s), %d warning(s).\n",
		version.Compiler, version.Language, len(files), errs, warns)
	fmt.Fprintln(w, "Tools: `nex check --brief`, `nex fix`, `nex run`, `nex explain <code>`.")
	for _, f := range files {
		fmt.Fprintf(w, "\n## %s (module %s)\n\n", f.File, f.Module)
		if len(f.Symbols) > 0 {
			fmt.Fprintln(w, "```nex")
			for _, s := range f.Symbols {
				if s.Doc != "" {
					for _, l := range strings.Split(strings.TrimSpace(s.Doc), "\n") {
						fmt.Fprintf(w, "/// %s\n", l)
					}
				}
				line := s.Signature
				if s.Value != "" {
					line += " = " + s.Value
				}
				fmt.Fprintf(w, "%s // line %d\n", line, s.Line)
			}
			fmt.Fprintln(w, "```")
		}
		for _, d := range f.Diagnostics {
			fmt.Fprintf(w, "- %s\n", d)
		}
	}
	if !*noRef {
		fmt.Fprintf(w, "\n---\n\n%s", ai.QuickReference)
	}
	return 0
}
