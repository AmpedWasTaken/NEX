package ast

import (
	"reflect"

	"github.com/AmpedWasTaken/NEX/compiler/source"
	"github.com/AmpedWasTaken/NEX/compiler/token"
)

// JSONSpan is the JSON form of a node's location.
type JSONSpan struct {
	Start     int `json:"start"`
	End       int `json:"end"`
	Line      int `json:"line"`
	Column    int `json:"column"`
	EndLine   int `json:"end_line"`
	EndColumn int `json:"end_column"`
}

// MakeJSONSpan resolves a span in file.
func MakeJSONSpan(file *source.File, s source.Span) JSONSpan {
	a, b := file.Position(s.Start), file.Position(s.End)
	return JSONSpan{Start: s.Start, End: s.End, Line: a.Line, Column: a.Column, EndLine: b.Line, EndColumn: b.Column}
}

var (
	nodeType   = reflect.TypeOf((*Node)(nil)).Elem()
	spanType   = reflect.TypeOf(source.Span{})
	kindType   = reflect.TypeOf(token.Kind(0))
	selfType   = reflect.TypeOf(SelfKind(0))
	baseType   = reflect.TypeOf(Base{})
	selfKindNm = map[SelfKind]string{NoSelf: "", SelfValue: "self", SelfMutVal: "mut self", SelfRef: "&self", SelfMutRef: "&mut self"}
)

// ToJSON converts a node into a JSON-ready value. Every node becomes an
// object with "node" (the Go type name, e.g. "FnDecl"), "span", and one key
// per field in snake_case. Nil children are omitted. The encoding is
// documented in docs/ai/compiler-interface.md.
func ToJSON(file *source.File, n Node) any {
	return encode(file, reflect.ValueOf(n))
}

func encode(file *source.File, v reflect.Value) any {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return nil
		}
		if v.Kind() == reflect.Interface {
			return encode(file, v.Elem())
		}
		if v.Type().Implements(nodeType) {
			return encodeNode(file, v)
		}
		return encode(file, v.Elem())
	case reflect.Slice:
		out := make([]any, 0, v.Len())
		for i := 0; i < v.Len(); i++ {
			out = append(out, encode(file, v.Index(i)))
		}
		return out
	case reflect.Struct:
		if v.Type() == spanType {
			return MakeJSONSpan(file, v.Interface().(source.Span))
		}
	}
	switch v.Type() {
	case kindType:
		return v.Interface().(token.Kind).String()
	case selfType:
		return selfKindNm[v.Interface().(SelfKind)]
	}
	if v.Kind() == reflect.Int32 { // rune
		return string(rune(v.Int()))
	}
	return v.Interface()
}

func encodeNode(file *source.File, p reflect.Value) any {
	node := p.Interface().(Node)
	obj := map[string]any{
		"node": p.Elem().Type().Name(),
		"span": MakeJSONSpan(file, node.Span()),
	}
	s := p.Elem()
	t := s.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Type == baseType || !f.IsExported() {
			continue
		}
		fv := s.Field(i)
		if (fv.Kind() == reflect.Interface || fv.Kind() == reflect.Pointer || fv.Kind() == reflect.Slice) && fv.IsNil() {
			continue
		}
		obj[snake(f.Name)] = encode(file, fv)
	}
	return obj
}

func snake(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			if i > 0 && !(s[i-1] >= 'A' && s[i-1] <= 'Z') {
				out = append(out, '_')
			}
			c += 'a' - 'A'
		}
		out = append(out, c)
	}
	return string(out)
}
