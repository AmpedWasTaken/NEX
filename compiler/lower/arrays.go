package lower

import (
	"github.com/AmpedWasTaken/NEX/compiler/ast"
	"github.com/AmpedWasTaken/NEX/compiler/ir"
	"github.com/AmpedWasTaken/NEX/compiler/token"
)

func (l *lowerer) lowerIndex(e *ast.IndexExpr) ir.Value {
	var slot *ir.Local
	if id, ok := e.X.(*ast.IdentExpr); ok {
		slot = l.locals[l.info.Uses[id.Name]]
	}
	if slot == nil {
		x := l.lowerExpr(e.X)
		if x == nil {
			return nil
		}
		slot = l.fn.NewLocal("", x.Type())
		l.emit(&ir.Store{At: at(e.X.Span()), Local: slot, Val: x})
	}
	i := l.lowerExpr(e.Index)
	if i == nil {
		return nil
	}
	dst := l.fn.NewReg(slot.T.Element())
	l.emit(&ir.IndexLoad{At: at(e.Sp), Dst: dst, Local: slot, Index: i})
	return dst
}

func (l *lowerer) lowerIndexAssign(s *ast.AssignStmt, ix *ast.IndexExpr) {
	id := ix.X.(*ast.IdentExpr)
	slot := l.locals[l.info.Uses[id.Name]]
	i := l.lowerExpr(ix.Index)
	if i == nil {
		return
	}
	v := l.lowerExpr(s.Value)
	if v == nil {
		return
	}
	if s.Op != token.Assign {
		cur := l.fn.NewReg(slot.T.Element())
		l.emit(&ir.IndexLoad{At: at(ix.Sp), Dst: cur, Local: slot, Index: i})
		v = l.binary(s.OpSpan, token.BinaryOf(s.Op), cur, v, slot.T.Element())
	}
	l.emit(&ir.IndexStore{At: at(ix.Sp), Local: slot, Index: i, Val: v})
}
