// Package diagnostics defines compiler diagnostics: stable codes, severities,
// source spans, help text, and text and JSON rendering.
//
// Every diagnostic code must be registered in codes.go. Reporting an
// unregistered code panics, so tests catch it immediately.
package diagnostics

import (
	"fmt"
	"sort"

	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// Severity of a diagnostic.
type Severity string

const (
	Error   Severity = "error"
	Warning Severity = "warning"
)

// Note is secondary information attached to a diagnostic, optionally
// pointing at another location.
type Note struct {
	Message string
	File    *source.File
	Span    source.Span
	HasSpan bool
}

// Diagnostic is one compiler message.
type Diagnostic struct {
	Code     string
	Severity Severity
	Message  string
	File     *source.File
	Span     source.Span
	Help     []string
	Notes    []Note
	Fixes    []Fix
}

// WithHelp appends help lines and returns d for chaining.
func (d *Diagnostic) WithHelp(lines ...string) *Diagnostic {
	d.Help = append(d.Help, lines...)
	return d
}

// WithNote appends a note pointing at span in file.
func (d *Diagnostic) WithNote(file *source.File, span source.Span, format string, args ...any) *Diagnostic {
	d.Notes = append(d.Notes, Note{Message: fmt.Sprintf(format, args...), File: file, Span: span, HasSpan: true})
	return d
}

// Bag collects diagnostics.
type Bag struct {
	list []*Diagnostic
}

// Report adds a diagnostic with the given code. The severity comes from the
// registry entry for the code.
func (b *Bag) Report(code string, file *source.File, span source.Span, format string, args ...any) *Diagnostic {
	info, ok := registry[code]
	if !ok {
		panic("diagnostics: unregistered code " + code)
	}
	d := &Diagnostic{
		Code:     code,
		Severity: info.Severity,
		Message:  fmt.Sprintf(format, args...),
		File:     file,
		Span:     span,
	}
	b.list = append(b.list, d)
	return d
}

// Add appends an existing diagnostic.
func (b *Bag) Add(d *Diagnostic) { b.list = append(b.list, d) }

// All returns the diagnostics sorted by file, position and code.
func (b *Bag) All() []*Diagnostic {
	out := append([]*Diagnostic(nil), b.list...)
	sort.SliceStable(out, func(i, j int) bool {
		a, c := out[i], out[j]
		an, cn := fileName(a.File), fileName(c.File)
		if an != cn {
			return an < cn
		}
		if a.Span.Start != c.Span.Start {
			return a.Span.Start < c.Span.Start
		}
		return a.Code < c.Code
	})
	return out
}

// HasErrors reports whether any diagnostic is an error.
func (b *Bag) HasErrors() bool { return b.ErrorCount() > 0 }

// ErrorCount returns the number of errors.
func (b *Bag) ErrorCount() int {
	n := 0
	for _, d := range b.list {
		if d.Severity == Error {
			n++
		}
	}
	return n
}

// WarningCount returns the number of warnings.
func (b *Bag) WarningCount() int {
	n := 0
	for _, d := range b.list {
		if d.Severity == Warning {
			n++
		}
	}
	return n
}

// Len returns the number of diagnostics.
func (b *Bag) Len() int { return len(b.list) }

func fileName(f *source.File) string {
	if f == nil {
		return ""
	}
	return f.Name
}
