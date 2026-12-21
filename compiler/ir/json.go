package ir

// JSON types for `nex ir --json`. The shape is documented in
// docs/compiler/ir.md and is versioned with the IR text format.

// JSONModule is a module.
type JSONModule struct {
	Module    string     `json:"module"`
	Functions []JSONFunc `json:"functions"`
}

// JSONFunc is a function.
type JSONFunc struct {
	Name   string      `json:"name"`
	Params []JSONParam `json:"params"`
	Result string      `json:"result"`
	Locals []JSONLocal `json:"locals"`
	Blocks []JSONBlock `json:"blocks"`
	Line   int         `json:"line"`
}

// JSONParam is a parameter.
type JSONParam struct {
	Name string `json:"name"`
	Reg  string `json:"reg"`
	Type string `json:"type"`
}

// JSONLocal is a local slot.
type JSONLocal struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

// JSONBlock is a basic block.
type JSONBlock struct {
	ID         string      `json:"id"`
	Instrs     []JSONInstr `json:"instrs"`
	Terminator JSONInstr   `json:"terminator"`
	Successors []string    `json:"successors"`
}

// JSONInstr is an instruction or terminator.
type JSONInstr struct {
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

// ToJSON converts a module. If fn is non-empty only that function is
// included (matching either the qualified or the bare name).
func ToJSON(m *Module, fn string) JSONModule {
	out := JSONModule{Module: m.Name, Functions: []JSONFunc{}}
	for _, f := range m.Funcs {
		if fn != "" && f.Name != fn && f.Name != m.Name+"."+fn {
			continue
		}
		jf := JSONFunc{Name: f.Name, Result: f.Result.String(), Params: []JSONParam{}, Locals: []JSONLocal{}, Blocks: []JSONBlock{}}
		if m.File != nil {
			jf.Line = m.File.Position(f.Span.Start).Line
		}
		for _, p := range f.Params {
			jf.Params = append(jf.Params, JSONParam{Name: p.Name, Reg: RegString(p.Reg), Type: p.Reg.T.String()})
		}
		for _, l := range f.Locals {
			jf.Locals = append(jf.Locals, JSONLocal{ID: LocalString(l), Name: l.Name, Type: l.T.String()})
		}
		for _, b := range f.Blocks {
			jb := JSONBlock{ID: BlockString(b), Instrs: []JSONInstr{}, Successors: []string{}}
			for _, in := range b.Instrs {
				jb.Instrs = append(jb.Instrs, m.jsonInstr(kindOf(in), InstrString(in), in.Pos().Start))
			}
			if b.Term != nil {
				jb.Terminator = m.jsonInstr(kindOf(b.Term), TermString(b.Term), b.Term.Pos().Start)
				for _, s := range Successors(b.Term) {
					jb.Successors = append(jb.Successors, BlockString(s))
				}
			}
			jf.Blocks = append(jf.Blocks, jb)
		}
		out.Functions = append(out.Functions, jf)
	}
	return out
}

func (m *Module) jsonInstr(kind, text string, off int) JSONInstr {
	j := JSONInstr{Kind: kind, Text: text}
	if m.File != nil {
		p := m.File.Position(off)
		j.Line, j.Column = p.Line, p.Column
	}
	return j
}

func kindOf(x any) string {
	switch x.(type) {
	case *Phi:
		return "phi"
	case *ArrayMake:
		return "array"
	case *IndexLoad:
		return "index.load"
	case *IndexStore:
		return "index.store"
	case *Load:
		return "load"
	case *Store:
		return "store"
	case *Binary:
		return "binary"
	case *Unary:
		return "unary"
	case *Conv:
		return "conv"
	case *Call:
		return "call"
	case *Print:
		return "print"
	case *Ret:
		return "ret"
	case *Jump:
		return "jump"
	case *Branch:
		return "branch"
	case *Panic:
		return "panic"
	case *Unreachable:
		return "unreachable"
	}
	return "unknown"
}
