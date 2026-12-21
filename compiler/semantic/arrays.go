package semantic

import (
	"go/constant"

	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/token"
	"github.com/AmpedWasTaken/NEX/compiler/types"
)

func (c *checker) resolveArray(t *ast.ArrayType) types.Type {
	elem := c.resolveType(t.Elem)
	if elem == types.Invalid {
		return types.Invalid
	}
	if !types.IsArrayElement(elem) {
		c.unsupported(t.Elem, "arrays of non-scalar types")
		return types.Invalid
	}
	// Lengths are compile-time expressions, not evaluated when the array is used.
	save := c.inConst
	c.inConst = true
	lt := c.checkExprAs(t.Len, types.Usize)
	c.inConst = save
	if lt == types.Invalid || !types.Identical(lt, types.Usize) {
		return types.Invalid
	}
	v, ok := c.value(t.Len)
	if ok {
		n, exact := constant.Uint64Val(v)
		if exact && n <= types.MaxArrayLen {
			return &types.Array{Elem: elem, Len: int(n)}
		}
	}
	c.errorf("NEX-E-CONST-001", t.Len.Span(), "array length must be a constant usize between 0 and %d", types.MaxArrayLen)
	return types.Invalid
}

func (c *checker) checkArray(e *ast.ArrayLit, want types.Type) types.Type {
	if c.constOnly(e) {
		return types.Invalid
	}
	if len(e.Elems) > types.MaxArrayLen {
		c.errorf("NEX-E-TYPE-006", e.Sp, "array literal exceeds %d elements", types.MaxArrayLen)
		return types.Invalid
	}
	var elem types.Type
	if a, ok := want.(*types.Array); ok {
		elem = a.Elem
	}
	if elem == nil && len(e.Elems) == 0 {
		c.errorf("NEX-E-TYPE-001", e.Sp, "empty array literal requires an array type annotation")
		return types.Invalid
	}
	diverges := false
	for _, x := range e.Elems {
		var t types.Type
		if elem == nil {
			t = c.checkExpr(x, nil)
			if t != types.Never {
				elem = t
			}
		} else {
			t = c.checkExprAs(x, elem)
		}
		diverges = diverges || t == types.Never
	}
	if elem == types.Invalid {
		return types.Invalid
	}
	if diverges {
		return types.Never
	}
	if !types.IsArrayElement(elem) {
		c.unsupported(e, "arrays of non-scalar types")
		return types.Invalid
	}
	return &types.Array{Elem: elem, Len: len(e.Elems)}
}

func (c *checker) checkIndex(e *ast.IndexExpr) types.Type {
	if c.constOnly(e) {
		return types.Invalid
	}
	t := c.checkExpr(e.X, nil)
	i := c.checkExprAs(e.Index, types.Usize)
	if t == types.Invalid || i == types.Invalid {
		return types.Invalid
	}
	if t == types.Never || i == types.Never {
		return types.Never
	}
	if a, ok := t.(*types.Array); ok {
		return a.Elem
	}
	c.errorf("NEX-E-TYPE-004", e.Sp, "cannot index a value of type %s", t)
	return types.Invalid
}

func (c *checker) checkIndexAssign(s *ast.AssignStmt, ix *ast.IndexExpr) {
	id, ok := ix.X.(*ast.IdentExpr)
	if !ok {
		c.unsupported(ix, "assignment through a non-variable array expression")
		return
	}
	t := c.checkIndex(ix)
	c.record(ix, t)
	if sym := c.info.Uses[id.Name]; sym != nil {
		if !sym.Mutable {
			c.errorf("NEX-E-MUT-001", id.Sp, "cannot assign to immutable array %s", sym.Name)
		}
		sym.assigned = true
	}
	c.checkExprAs(s.Value, t)
	if s.Op != token.Assign && t != types.Invalid && t != types.Never {
		if _, ok := c.binaryResult(token.BinaryOf(s.Op), t); !ok {
			c.errorf("NEX-E-TYPE-004", s.OpSpan, "operator %s cannot be applied to %s", s.Op, t)
		}
	}
}
