// Package source holds NEX source files and maps byte offsets to
// human-readable positions.
//
// Positions are byte offsets into the file. Lines and columns are 1-based;
// columns count Unicode code points, not bytes, so a tab or a multi-byte
// character each count as one column.
package source

import (
	"sort"
	"unicode/utf8"
)

// Span is a half-open byte range [Start, End) within one file.
type Span struct {
	Start int
	End   int
}

// Join returns the smallest span covering both a and b.
func Join(a, b Span) Span {
	s := a
	if b.Start < s.Start {
		s.Start = b.Start
	}
	if b.End > s.End {
		s.End = b.End
	}
	return s
}

// File is one source file. Content is never modified after creation.
type File struct {
	Name    string
	Content []byte
	lines   []int // byte offset of the start of each line
}

// NewFile creates a File and indexes its line starts.
func NewFile(name string, content []byte) *File {
	f := &File{Name: name, Content: content, lines: []int{0}}
	for i, b := range content {
		if b == '\n' {
			f.lines = append(f.lines, i+1)
		}
	}
	return f
}

// Position is a resolved location.
type Position struct {
	Offset int `json:"offset"`
	Line   int `json:"line"`
	Column int `json:"column"`
}

// Position resolves a byte offset. Offsets past the end clamp to the end.
func (f *File) Position(offset int) Position {
	if offset < 0 {
		offset = 0
	}
	if offset > len(f.Content) {
		offset = len(f.Content)
	}
	line := sort.Search(len(f.lines), func(i int) bool { return f.lines[i] > offset }) - 1
	start := f.lines[line]
	col := utf8.RuneCount(f.Content[start:offset]) + 1
	return Position{Offset: offset, Line: line + 1, Column: col}
}

// LineCount returns the number of lines in the file.
func (f *File) LineCount() int { return len(f.lines) }

// Line returns the text of the 1-based line n without its line terminator.
func (f *File) Line(n int) string {
	if n < 1 || n > len(f.lines) {
		return ""
	}
	start := f.lines[n-1]
	end := len(f.Content)
	if n < len(f.lines) {
		end = f.lines[n] - 1
	}
	if end > start && f.Content[end-1] == '\r' {
		end--
	}
	return string(f.Content[start:end])
}

// Text returns the source text covered by a span.
func (f *File) Text(s Span) string {
	if s.Start < 0 || s.End > len(f.Content) || s.Start > s.End {
		return ""
	}
	return string(f.Content[s.Start:s.End])
}
