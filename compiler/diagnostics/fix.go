package diagnostics

import (
	"fmt"
	"sort"

	"github.com/AmpedWasTaken/NEX/compiler/source"
)

// Applicability says whether a fix may be applied without review.
type Applicability string

const (
	// Always: the fix is what the code evidently intends and keeps the
	// rest of the program unchanged. `nex fix` applies these by default.
	Always Applicability = "always"
	// Maybe: a likely fix (a typo guess, a conversion) that a person or
	// agent should confirm. `nex fix --all` applies these too.
	Maybe Applicability = "maybe"
)

// Edit replaces the bytes in Span with NewText. An empty span inserts.
type Edit struct {
	Span    source.Span
	NewText string
}

// Fix is a machine-applicable suggestion: a set of edits to one file.
type Fix struct {
	Message       string
	Applicability Applicability
	Edits         []Edit
}

// WithFix attaches a fix and returns d for chaining. It is safe to call on
// a nil diagnostic (a suppressed report).
func (d *Diagnostic) WithFix(app Applicability, message string, edits ...Edit) *Diagnostic {
	if d == nil {
		return d
	}
	d.Fixes = append(d.Fixes, Fix{Message: message, Applicability: app, Edits: edits})
	return d
}

// JSONEdit is an edit in the JSON form. Positions use the same conventions
// as diagnostics: 1-based lines, columns in code points, byte offsets in
// range.
type JSONEdit struct {
	Range     JSONRange `json:"range"`
	Line      int       `json:"line"`
	Column    int       `json:"column"`
	EndLine   int       `json:"end_line"`
	EndColumn int       `json:"end_column"`
	NewText   string    `json:"new_text"`
}

// JSONFix is a fix in the JSON form.
type JSONFix struct {
	Message       string        `json:"message"`
	Applicability Applicability `json:"applicability"`
	Edits         []JSONEdit    `json:"edits"`
}

func fixesToJSON(f *source.File, fixes []Fix) []JSONFix {
	out := []JSONFix{}
	for _, fx := range fixes {
		jf := JSONFix{Message: fx.Message, Applicability: fx.Applicability, Edits: []JSONEdit{}}
		for _, e := range fx.Edits {
			je := JSONEdit{Range: JSONRange{Start: e.Span.Start, End: e.Span.End}, NewText: e.NewText}
			if f != nil {
				s, en := f.Position(e.Span.Start), f.Position(e.Span.End)
				je.Line, je.Column, je.EndLine, je.EndColumn = s.Line, s.Column, en.Line, en.Column
			}
			jf.Edits = append(jf.Edits, je)
		}
		out = append(out, jf)
	}
	return out
}

// Apply applies edits to content. Edits are applied in order of position;
// an edit that overlaps an earlier one is skipped. It returns the new
// content and the number of edits applied.
func Apply(content []byte, edits []Edit) ([]byte, int, error) {
	sorted := append([]Edit(nil), edits...)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Span.Start < sorted[j].Span.Start })
	var out []byte
	pos, applied := 0, 0
	for _, e := range sorted {
		if e.Span.Start < 0 || e.Span.End > len(content) || e.Span.Start > e.Span.End {
			return nil, 0, fmt.Errorf("edit %d..%d is outside the file", e.Span.Start, e.Span.End)
		}
		if e.Span.Start < pos {
			continue // overlaps an edit already applied
		}
		out = append(out, content[pos:e.Span.Start]...)
		out = append(out, e.NewText...)
		pos = e.Span.End
		applied++
	}
	out = append(out, content[pos:]...)
	return out, applied, nil
}
