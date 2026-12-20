package diagnostics

import (
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// JSONRange is a byte range in the JSON form.
type JSONRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// JSONNote is a note in the JSON form.
type JSONNote struct {
	Message string     `json:"message"`
	File    string     `json:"file,omitempty"`
	Line    int        `json:"line,omitempty"`
	Column  int        `json:"column,omitempty"`
	Range   *JSONRange `json:"range,omitempty"`
}

// JSONDiagnostic is the stable machine-readable form of a diagnostic.
// Field names are part of the NEX tooling contract; see
// docs/ai/diagnostics-format.md.
type JSONDiagnostic struct {
	Code      string     `json:"code"`
	Severity  Severity   `json:"severity"`
	Message   string     `json:"message"`
	File      string     `json:"file"`
	Line      int        `json:"line"`
	Column    int        `json:"column"`
	EndLine   int        `json:"end_line"`
	EndColumn int        `json:"end_column"`
	Range     JSONRange  `json:"range"`
	Help      []string   `json:"help"`
	Notes     []JSONNote `json:"notes"`
	Fixes     []JSONFix  `json:"fixes"`
}

// ToJSON converts a diagnostic to its JSON form.
func (d *Diagnostic) ToJSON() JSONDiagnostic {
	j := JSONDiagnostic{
		Code:     d.Code,
		Severity: d.Severity,
		Message:  d.Message,
		Range:    JSONRange{Start: d.Span.Start, End: d.Span.End},
		Help:     append([]string{}, d.Help...),
		Notes:    []JSONNote{},
	}
	if d.File != nil {
		j.File = d.File.Name
		s := d.File.Position(d.Span.Start)
		e := d.File.Position(d.Span.End)
		j.Line, j.Column, j.EndLine, j.EndColumn = s.Line, s.Column, e.Line, e.Column
	}
	j.Fixes = fixesToJSON(d.File, d.Fixes)
	for _, n := range d.Notes {
		jn := JSONNote{Message: n.Message}
		if n.HasSpan && n.File != nil {
			p := n.File.Position(n.Span.Start)
			jn.File, jn.Line, jn.Column = n.File.Name, p.Line, p.Column
			jn.Range = &JSONRange{Start: n.Span.Start, End: n.Span.End}
		}
		j.Notes = append(j.Notes, jn)
	}
	return j
}

// WriteText renders a diagnostic for humans:
//
//	main.nex:3:5: error[NEX-E-NAME-001]: unknown name `cout`
//	   3 |     cout(1)
//	     |     ^^^^
//	  = help: did you mean `count`?
func (d *Diagnostic) WriteText(w io.Writer) {
	if d.File == nil {
		fmt.Fprintf(w, "%s[%s]: %s\n", d.Severity, d.Code, d.Message)
	} else {
		p := d.File.Position(d.Span.Start)
		fmt.Fprintf(w, "%s:%d:%d: %s[%s]: %s\n", d.File.Name, p.Line, p.Column, d.Severity, d.Code, d.Message)
		writeSnippet(w, d)
	}
	for _, n := range d.Notes {
		if n.HasSpan && n.File != nil {
			p := n.File.Position(n.Span.Start)
			fmt.Fprintf(w, "  = note: %s (%s:%d:%d)\n", n.Message, n.File.Name, p.Line, p.Column)
		} else {
			fmt.Fprintf(w, "  = note: %s\n", n.Message)
		}
	}
	for _, h := range d.Help {
		fmt.Fprintf(w, "  = help: %s\n", h)
	}
}

func writeSnippet(w io.Writer, d *Diagnostic) {
	start := d.File.Position(d.Span.Start)
	end := d.File.Position(d.Span.End)
	line := d.File.Line(start.Line)
	gutter := len(fmt.Sprint(start.Line))
	fmt.Fprintf(w, " %*d | %s\n", gutter, start.Line, strings.ReplaceAll(line, "\t", " "))
	width := 1
	if end.Line == start.Line && end.Column > start.Column {
		width = end.Column - start.Column
	} else if end.Line > start.Line {
		width = utf8.RuneCountInString(line) - start.Column + 1
		if width < 1 {
			width = 1
		}
	}
	fmt.Fprintf(w, " %*s | %s%s\n", gutter, "", strings.Repeat(" ", start.Column-1), strings.Repeat("^", width))
}
