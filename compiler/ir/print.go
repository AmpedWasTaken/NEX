package ir

import (
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// WriteText writes the textual form of a module.
func WriteText(w io.Writer, m *Module) {
	fmt.Fprintf(w, "module %s\n", m.Name)
	for _, f := range m.Funcs {
		fmt.Fprintln(w)
		WriteFunc(w, m, f)
	}
}

// WriteFunc writes one function.
func WriteFunc(w io.Writer, m *Module, f *Func) {
	var params []string
	for _, p := range f.Params {
		params = append(params, fmt.Sprintf("%s: %s %s", RegString(p.Reg), p.Reg.T, p.Name))
	}
	fmt.Fprintf(w, "func @%s(%s) -> %s {\n", f.Name, strings.Join(params, ", "), f.Result)
	for _, l := range f.Locals {
		fmt.Fprintf(w, "  local %s: %s\n", LocalString(l), l.T)
	}
	for _, b := range f.Blocks {
		fmt.Fprintf(w, "%s:\n", BlockString(b))
		for _, in := range b.Instrs {
			writeLine(w, m, InstrString(in), in.Pos().Start)
		}
		if b.Term != nil {
			writeLine(w, m, TermString(b.Term), b.Term.Pos().Start)
		} else {
			fmt.Fprintf(w, "    <missing terminator>\n")
		}
	}
	fmt.Fprintln(w, "}")
}

func writeLine(w io.Writer, m *Module, s string, off int) {
	if m != nil && m.File != nil {
		p := m.File.Position(off)
		fmt.Fprintf(w, "    %-44s ; %d:%d\n", s, p.Line, p.Column)
		return
	}
	fmt.Fprintf(w, "    %s\n", s)
}

// RegString formats a register.
func RegString(r *Reg) string { return "%" + strconv.Itoa(r.ID) }

// LocalString formats a local slot.
func LocalString(l *Local) string {
	if l.Name != "" {
		return fmt.Sprintf("$%d.%s", l.ID, l.Name)
	}
	return fmt.Sprintf("$%d", l.ID)
}

// BlockString formats a block label.
func BlockString(b *Block) string {
	if b.Label != "" {
		return fmt.Sprintf("bb%d.%s", b.ID, b.Label)
	}
	return fmt.Sprintf("bb%d", b.ID)
}

// ValueString formats an operand.
func ValueString(v Value) string {
	switch v := v.(type) {
	case *Reg:
		return RegString(v)
	case *Const:
		return ConstString(v)
	case nil:
		return "<nil>"
	}
	return "?"
}

// ConstString formats a constant with its type.
func ConstString(c *Const) string {
	switch c.T.Kind {
	case TBool:
		return fmt.Sprintf("bool %t", c.Int != 0)
	case TInt:
		if c.T.Signed {
			return fmt.Sprintf("%s %d", c.T, signExtend(c.Int, c.T.Bits))
		}
		return fmt.Sprintf("%s %d", c.T, c.Int)
	case TFloat:
		if math.IsInf(c.Float, 0) || math.IsNaN(c.Float) {
			return fmt.Sprintf("%s %v", c.T, c.Float)
		}
		return fmt.Sprintf("%s %s", c.T, strconv.FormatFloat(c.Float, 'g', -1, 64))
	case TChar:
		return fmt.Sprintf("char %s", strconv.QuoteRune(rune(c.Int)))
	case TStr:
		return fmt.Sprintf("str %s", strconv.Quote(c.Str))
	}
	return "void"
}

func signExtend(v uint64, bits int) int64 {
	shift := 64 - bits
	return int64(v<<shift) >> shift
}

// InstrString formats an instruction.
func InstrString(in Instr) string {
	switch in := in.(type) {
	case *ArrayMake:
		var elems []string
		for _, v := range in.Elems {
			elems = append(elems, ValueString(v))
		}
		return fmt.Sprintf("%s = array %s [%s]", RegString(in.Dst), in.Dst.T, strings.Join(elems, ", "))
	case *IndexLoad:
		return fmt.Sprintf("%s = index.load %s, %s", RegString(in.Dst), LocalString(in.Local), ValueString(in.Index))
	case *IndexStore:
		return fmt.Sprintf("index.store %s, %s, %s", LocalString(in.Local), ValueString(in.Index), ValueString(in.Val))
	case *Load:
		return fmt.Sprintf("%s = load %s", RegString(in.Dst), LocalString(in.Local))
	case *Store:
		return fmt.Sprintf("store %s, %s", LocalString(in.Local), ValueString(in.Val))
	case *Phi:
		var b strings.Builder
		b.WriteString(RegString(in.Dst))
		b.WriteString(" = phi ")
		b.WriteString(in.Dst.T.String())
		for i, e := range in.Edges {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(" [")
			b.WriteString(BlockString(e.Pred))
			b.WriteString(": ")
			b.WriteString(ValueString(e.Val))
			b.WriteString("]")
		}
		return b.String()
	case *Binary:
		return fmt.Sprintf("%s = %s %s %s, %s", RegString(in.Dst), in.Op, in.X.Type(), ValueString(in.X), ValueString(in.Y)) + safeSuffix(in.Safe)
	case *Unary:
		return fmt.Sprintf("%s = %s %s %s", RegString(in.Dst), in.Op, in.X.Type(), ValueString(in.X)) + safeSuffix(in.Safe)
	case *Conv:
		return fmt.Sprintf("%s = %s %s %s to %s", RegString(in.Dst), in.Kind, in.X.Type(), ValueString(in.X), in.Dst.T)
	case *Call:
		var args []string
		for _, a := range in.Args {
			args = append(args, ValueString(a))
		}
		call := fmt.Sprintf("call @%s(%s)", in.Func.Name, strings.Join(args, ", "))
		if in.Dst != nil {
			return RegString(in.Dst) + " = " + call
		}
		return call
	case *Print:
		name := "print"
		if in.Newline {
			name = "println"
		}
		if in.Val == nil {
			return name
		}
		return fmt.Sprintf("%s %s", name, ValueString(in.Val))
	}
	return "?"
}

// safeSuffix renders proven Safety bits, e.g. " !no-overflow".
func safeSuffix(s Safety) string {
	if s == 0 {
		return ""
	}
	return " !" + strings.ReplaceAll(s.String(), " ", " !")
}

// TermString formats a terminator.
func TermString(t Term) string {
	switch t := t.(type) {
	case *Ret:
		if t.Val == nil {
			return "ret"
		}
		return "ret " + ValueString(t.Val)
	case *Jump:
		return "jump " + BlockString(t.Target)
	case *Branch:
		return fmt.Sprintf("branch %s, %s, %s", ValueString(t.Cond), BlockString(t.Then), BlockString(t.Else))
	case *Panic:
		return "panic " + ValueString(t.Msg)
	case *Unreachable:
		return "unreachable"
	}
	return "?"
}
