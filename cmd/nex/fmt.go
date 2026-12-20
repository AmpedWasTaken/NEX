package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/AmpedWasTaken/NEX/compiler/driver"
	"github.com/AmpedWasTaken/NEX/compiler/format"
)

type fmtResult struct {
	File    string `json:"file"`
	Changed bool   `json:"changed"`
	Error   string `json:"error,omitempty"`
}

// fmtCmd implements `nex fmt`: rewrite files in the canonical layout.
func (c *cli) fmtCmd(args []string) int {
	fs := newFlags("fmt", c.stderr)
	check := fs.Bool("check", false, "do not write; exit 1 if any file is not formatted")
	toStdout := fs.Bool("stdout", false, "print the formatted file instead of writing it (one file)")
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
			fmt.Fprintf(c.stderr, "nex fmt: %v\n", err)
			return 2
		}
		files = append(files, fl...)
	}
	if *toStdout && len(files) != 1 {
		fmt.Fprintln(c.stderr, "nex fmt: --stdout needs exactly one file")
		return 2
	}
	var results []fmtResult
	failed, changed := false, false
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(c.stderr, "nex fmt: %v\n", err)
			return 2
		}
		r := fmtResult{File: path}
		out, err := format.Source(path, src)
		if err != nil {
			r.Error = err.Error()
			failed = true
			results = append(results, r)
			var se *format.SyntaxError
			if !*asJSON && !errors.As(err, &se) {
				fmt.Fprintf(c.stderr, "nex fmt: %s: %v\n", path, err)
			} else if !*asJSON {
				fmt.Fprintf(c.stderr, "nex fmt: %v\n", err)
			}
			continue
		}
		r.Changed = !bytes.Equal(out, src)
		changed = changed || r.Changed
		results = append(results, r)
		switch {
		case *toStdout:
			c.stdout.Write(out)
		case *check:
			if r.Changed && !*asJSON {
				fmt.Fprintf(c.stdout, "%s: not formatted\n", path)
			}
		case r.Changed:
			if err := os.WriteFile(path, out, 0o644); err != nil {
				fmt.Fprintf(c.stderr, "nex fmt: %v\n", err)
				return 2
			}
			if !*asJSON {
				fmt.Fprintf(c.stdout, "formatted %s\n", path)
			}
		}
	}
	if *asJSON {
		out := header()
		out["files"] = results
		out["written"] = !*check && !*toStdout
		c.writeJSON(out)
	}
	if failed {
		return 1
	}
	if *check && changed {
		return 1
	}
	return 0
}
