package ir

import (
	"fmt"
	"strings"
	"testing"
)

func TestDominance(t *testing.T) {
	typ := Int(32, true)
	for _, bad := range []bool{false, true} {
		f := &Func{Name: "diamond", Result: typ}
		entry := f.NewBlock("entry")
		left := f.NewBlock("left")
		right := f.NewBlock("right")
		end := f.NewBlock("end")
		v := f.NewReg(typ)
		c := &Const{T: typ, Int: 1}
		def := &Binary{Dst: v, Op: OpAdd, X: c, Y: c}
		if bad {
			left.Instrs = []Instr{def}
		} else {
			entry.Instrs = []Instr{def}
		}
		entry.Term = &Branch{Cond: &Const{T: Bool, Int: 1}, Then: left, Else: right}
		left.Term = &Jump{Target: end}
		right.Term = &Jump{Target: end}
		end.Term = &Ret{Val: v}
		errs := Verify(&Module{Funcs: []*Func{f}})
		if bad {
			if !strings.Contains(fmt.Sprint(errs), "does not dominate use") {
				t.Fatalf("want dominance failure, got %v", errs)
			}
		} else if len(errs) != 0 {
			t.Fatal(errs)
		}
	}
}

func TestUseBeforeDefinition(t *testing.T) {
	f := &Func{Name: "forward", Result: Void}
	b := f.NewBlock("entry")
	typ := Int(32, true)
	v := f.NewReg(typ)
	c := &Const{T: typ, Int: 1}
	b.Instrs = []Instr{&Print{Val: v}, &Binary{Dst: v, Op: OpAdd, X: c, Y: c}}
	b.Term = &Ret{}
	if errs := Verify(&Module{Funcs: []*Func{f}}); !strings.Contains(fmt.Sprint(errs), "before its definition") {
		t.Fatalf("want use-before-definition failure, got %v", errs)
	}
}

func TestArrayIRInvalidTypes(t *testing.T) {
	f := &Func{Name: "array", Result: Void}
	b := f.NewBlock("entry")
	at := Array(Int(32, true), 1)
	local := f.NewLocal("a", at)
	wrong := &Const{T: Bool}
	b.Instrs = []Instr{
		&ArrayMake{Dst: f.NewReg(at), Elems: []Value{wrong}},
		&IndexLoad{Dst: f.NewReg(Bool), Local: local, Index: wrong},
		&IndexStore{Local: local, Index: &Const{T: Int(64, false)}, Val: wrong},
	}
	b.Term = &Ret{}
	errs := fmt.Sprint(Verify(&Module{Funcs: []*Func{f}}))
	for _, msg := range []string{"array element type mismatch", "invalid array load", "invalid array store"} {
		if !strings.Contains(errs, msg) {
			t.Fatalf("want %q, got %s", msg, errs)
		}
	}
}
