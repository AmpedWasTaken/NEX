// Package types defines the semantic types of NEX.
//
// Basic types are singletons; use Identical to compare composite types.
package types

import (
	"fmt"
	"math"
	"math/big"
	"strings"
)

// Type is a semantic type.
type Type interface {
	String() string
	isType()
}

// Kind identifies a basic type.
type Kind int

const (
	KInvalid Kind = iota // the type of erroneous expressions; suppresses cascades
	KUnit                // ()
	KNever               // ! : the type of expressions that never produce a value
	KBool
	KChar
	KStr
	KI8
	KI16
	KI32
	KI64
	KIsize
	KU8
	KU16
	KU32
	KU64
	KUsize
	KF32
	KF64
)

// Basic is a built-in scalar type.
type Basic struct {
	Kind Kind
	Name string
}

func (b *Basic) String() string { return b.Name }
func (*Basic) isType()          {}

// The basic types.
var (
	Invalid = &Basic{KInvalid, "<invalid>"}
	Unit    = &Basic{KUnit, "()"}
	Never   = &Basic{KNever, "!"}
	Bool    = &Basic{KBool, "bool"}
	Char    = &Basic{KChar, "char"}
	Str     = &Basic{KStr, "str"}
	I8      = &Basic{KI8, "i8"}
	I16     = &Basic{KI16, "i16"}
	I32     = &Basic{KI32, "i32"}
	I64     = &Basic{KI64, "i64"}
	Isize   = &Basic{KIsize, "isize"}
	U8      = &Basic{KU8, "u8"}
	U16     = &Basic{KU16, "u16"}
	U32     = &Basic{KU32, "u32"}
	U64     = &Basic{KU64, "u64"}
	Usize   = &Basic{KUsize, "usize"}
	F32     = &Basic{KF32, "f32"}
	F64     = &Basic{KF64, "f64"}
)

// ByName maps the names usable in source to basic types.
var ByName = map[string]*Basic{
	"bool": Bool, "char": Char, "str": Str,
	"i8": I8, "i16": I16, "i32": I32, "i64": I64, "isize": Isize,
	"u8": U8, "u16": U16, "u32": U32, "u64": U64, "usize": Usize,
	"f32": F32, "f64": F64,
}

// PointerBits is the pointer width of all currently supported targets.
// isize and usize have this width.
const PointerBits = 64

func basic(t Type) (*Basic, bool) {
	b, ok := t.(*Basic)
	return b, ok
}

// IsInteger reports whether t is a signed or unsigned integer type.
func IsInteger(t Type) bool {
	b, ok := basic(t)
	return ok && b.Kind >= KI8 && b.Kind <= KUsize
}

// IsSigned reports whether t is a signed integer type.
func IsSigned(t Type) bool {
	b, ok := basic(t)
	return ok && b.Kind >= KI8 && b.Kind <= KIsize
}

// IsFloat reports whether t is f32 or f64.
func IsFloat(t Type) bool {
	b, ok := basic(t)
	return ok && (b.Kind == KF32 || b.Kind == KF64)
}

// IsNumeric reports whether t is an integer or float type.
func IsNumeric(t Type) bool { return IsInteger(t) || IsFloat(t) }

// Bits returns the width in bits of an integer, float, bool or char type.
func Bits(t Type) int {
	b, _ := basic(t)
	if b == nil {
		return 0
	}
	switch b.Kind {
	case KBool:
		return 1
	case KI8, KU8:
		return 8
	case KI16, KU16:
		return 16
	case KI32, KU32, KChar, KF32:
		return 32
	case KI64, KU64, KF64:
		return 64
	case KIsize, KUsize:
		return PointerBits
	}
	return 0
}

// IntRange returns the inclusive bounds of an integer type.
func IntRange(t Type) (min, max *big.Int) {
	bits := uint(Bits(t))
	one := big.NewInt(1)
	if IsSigned(t) {
		max = new(big.Int).Sub(new(big.Int).Lsh(one, bits-1), one)
		min = new(big.Int).Neg(new(big.Int).Lsh(one, bits-1))
		return
	}
	return big.NewInt(0), new(big.Int).Sub(new(big.Int).Lsh(one, bits), one)
}

// FitsInt reports whether v is representable in integer type t.
func FitsInt(t Type, v *big.Int) bool {
	lo, hi := IntRange(t)
	return v.Cmp(lo) >= 0 && v.Cmp(hi) <= 0
}

// FitsFloat reports whether v is finite in float type t.
func FitsFloat(t Type, v float64) bool {
	if math.IsInf(v, 0) || math.IsNaN(v) {
		return false
	}
	if t == F32 {
		return math.Abs(v) <= math.MaxFloat32
	}
	return true
}

// IsPrintable reports whether print/println accept a value of type t.
func IsPrintable(t Type) bool {
	b, ok := basic(t)
	if !ok {
		return false
	}
	return b.Kind == KBool || b.Kind == KChar || b.Kind == KStr || IsNumeric(t)
}

// MaxArrayLen bounds fixed-size stack arrays in the initial implementation.
const MaxArrayLen = 65536

// Array is a fixed-size, by-value array of scalar elements.
type Array struct {
	Elem Type
	Len  int
}

func (a *Array) String() string { return fmt.Sprintf("[%s; %d]", a.Elem, a.Len) }
func (*Array) isType()          {}

func IsArrayElement(t Type) bool { return IsNumeric(t) || t == Bool || t == Char || t == Str }

// Func is a function type.
type Func struct {
	Params []Type
	Result Type
}

func (f *Func) String() string {
	var b strings.Builder
	b.WriteString("fn(")
	for i, p := range f.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(p.String())
	}
	b.WriteString(")")
	if f.Result != Unit {
		b.WriteString(" -> ")
		b.WriteString(f.Result.String())
	}
	return b.String()
}
func (*Func) isType() {}

// Identical reports whether two types are the same type.
func Identical(a, b Type) bool {
	if a == b {
		return true
	}
	if aa, ok := a.(*Array); ok {
		bb, ok := b.(*Array)
		return ok && aa.Len == bb.Len && Identical(aa.Elem, bb.Elem)
	}
	fa, ok1 := a.(*Func)
	fb, ok2 := b.(*Func)
	if !ok1 || !ok2 || len(fa.Params) != len(fb.Params) || !Identical(fa.Result, fb.Result) {
		return false
	}
	for i := range fa.Params {
		if !Identical(fa.Params[i], fb.Params[i]) {
			return false
		}
	}
	return true
}

// AssignableTo reports whether a value of type v can be used where type t
// is expected. Never is assignable to everything; Invalid is assignable to
// and from everything (to avoid cascading errors).
func AssignableTo(v, t Type) bool {
	return v == Never || v == Invalid || t == Invalid || Identical(v, t)
}
