package main

import (
	"go/constant"
	"go/types"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// mayPanicMidway: fd may panic after it has written to the T in s. A caller
// that recovers there holds a T whose rule nothing checked.
func (t *translator) mayPanicMidway(fd *gnolang.FuncDecl, s invSlot) bool {
	if len(t.tinv.writes[slotKey(t.declName(fd), s.name)]) == 0 {
		return false
	}
	for _, st := range fd.Body {
		if _, ok := st.(*gnolang.DeferStmt); ok {
			return true
		}
	}
	head := *fd
	for i := range fd.Body {
		head.Body = fd.Body[:i+1]
		if w, calls := t.slotWrites(&head, s.name, t.structNamed(s.typ)); len(w)+len(calls) > 0 {
			m := midway{t: t, slot: s.name, gives: resultTypes(t.funcObject(fd))}
			m.run(fd.Body[i:])
			return m.bad
		}
	}
	return false
}

// litPanicsMidway is mayPanicMidway for the function literals in fd, which run
// on their own and which no nopanic of fd covers.
func (t *translator) litPanicsMidway(fd *gnolang.FuncDecl, s invSlot) bool {
	bad := false
	gnolang.Transcribe(fd, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if x, ok := n.(*gnolang.FuncLitExpr); ok && stage == gnolang.TRANS_ENTER {
			lit := gnolang.FuncDecl{Body: x.Body}
			if w, calls := t.slotWrites(&lit, s.name, t.structNamed(s.typ)); len(w)+len(calls) > 0 {
				m := midway{t: t, slot: s.name}
				if sig, ok := t.ti.at(x.GetSpan()).(*types.Signature); ok {
					m.gives = sig.Results()
				}
				m.run(x.Body)
				bad = bad || m.bad
			}
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return bad
}

// midway walks statements in the order they run. wrote: the T may be changed
// by now. Whatever it does not know counts as a write that may also panic.
type midway struct {
	t          *translator
	slot       string
	gives      *types.Tuple // what the function returns
	wrote, bad bool
}

func resultTypes(f *types.Func) *types.Tuple {
	if f == nil {
		return nil
	}
	return f.Signature().Results()
}

func (m *midway) run(body gnolang.Body) {
	for _, st := range body {
		m.stmt(st)
	}
}

func (m *midway) stmt(st gnolang.Stmt) {
	switch x := st.(type) {
	case nil, *gnolang.EmptyStmt:
	case *gnolang.IncDecStmt:
		m.assign(m.calm(x.X), x.X)
	case *gnolang.AssignStmt:
		calm := x.Op != gnolang.QUO_ASSIGN && x.Op != gnolang.REM_ASSIGN && x.Op != gnolang.SHL_ASSIGN && x.Op != gnolang.SHR_ASSIGN ||
			len(x.Rhs) == 1 && m.positive(x.Rhs[0])
		calls := false
		for _, e := range x.Rhs {
			calm = m.calm(e) && calm
			calls = calls || m.calls(e)
		}
		for i, e := range x.Lhs {
			calm = m.calm(e) && calm
			if len(x.Lhs) == len(x.Rhs) {
				to := m.t.ti.at(e.GetSpan())
				n, name := e.(*gnolang.NameExpr)
				calm = calm && (to == nil && x.Op == gnolang.DEFINE || name && n.Name == "_" || m.keepsType(x.Rhs[i], to))
			}
		}
		m.wrote = m.wrote || len(x.Lhs) > 1 && !calm
		m.bad = m.bad || calls
		m.assign(calm, x.Lhs...)
	case *gnolang.ReturnStmt:
		for i, e := range x.Results {
			m.eval(e)
			m.bad = m.bad || m.wrote && !(i < m.gives.Len() && m.keepsType(e, m.gives.At(i).Type()))
		}
	case *gnolang.BlockStmt:
		m.run(x.Body)
	case *gnolang.IfStmt:
		m.stmt(x.Init)
		m.eval(x.Cond)
		before := m.wrote
		m.run(x.Then.Body)
		then := m.wrote
		m.wrote = before
		m.run(x.Else.Body)
		m.wrote = m.wrote || then
	default:
		m.wrote, m.bad = true, true
	}
}

// keepsType: e goes into a to without a conversion that the VM stops when e is
// another realm's: of a value that is not basic, into another type of its kind.
func (m *midway) keepsType(e gnolang.Expr, to types.Type) bool {
	from := m.t.ti.at(e.GetSpan())
	if m.t.ti.isNil(e) || from != nil && to != nil && (types.Identical(from, to) || types.IsInterface(to)) {
		return true
	}
	_, basic := underlying(from).(*types.Basic)
	return basic
}

// assign: a store whose sides were worked out, calm or not, before it.
func (m *midway) assign(calm bool, lhs ...gnolang.Expr) {
	m.bad = m.bad || m.wrote && !calm
	for _, e := range lhs {
		n, ok := e.(*gnolang.NameExpr)
		m.wrote = m.wrote || !ok
		m.bad = m.bad || ok && string(n.Name) == m.slot
	}
}

// eval: e runs for its value; a call in it may write to the T and panic.
func (m *midway) eval(e gnolang.Expr) {
	m.bad = m.bad || m.calls(e) || m.wrote && !m.calm(e)
}

// calls: something in e runs code this does not follow.
func (m *midway) calls(e gnolang.Expr) bool {
	found := false
	gnolang.Transcribe(cloneExpr(e), func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, stage gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
		if c, ok := n.(*gnolang.CallExpr); ok && stage == gnolang.TRANS_ENTER && m.t.ti.builtin(c.Func) == "" && !m.t.ti.denotesType(c.Func.GetSpan()) {
			found = true
		}
		return n, gnolang.TRANS_CONTINUE
	})
	return found
}

// positive: e is a constant above zero, so dividing or shifting by it is safe.
func (m *midway) positive(e gnolang.Expr) bool {
	v := m.t.ti.constantRaw(e.GetSpan())
	return v != nil && v.Kind() == constant.Int && constant.Sign(v) > 0
}

// calm: working out e cannot panic, given that the T itself is not nil.
func (m *midway) calm(e gnolang.Expr) bool {
	typ := m.t.ti.at(e.GetSpan())
	switch x := e.(type) {
	case nil, *gnolang.NameExpr, *gnolang.BasicLitExpr:
		return true
	case *gnolang.UnaryExpr:
		return m.calm(x.X)
	case *gnolang.BinaryExpr:
		switch x.Op {
		case gnolang.QUO, gnolang.REM, gnolang.SHL, gnolang.SHR:
			if !m.positive(x.Right) {
				return false
			}
		case gnolang.EQL, gnolang.NEQ: // two equal interfaces compare what they hold
			for _, side := range []gnolang.Expr{x.Left, x.Right} {
				if m.t.ti.isNil(side) {
					return m.calm(x.Left) && m.calm(x.Right)
				}
				if st := m.t.ti.at(side.GetSpan()); st == nil {
					return false
				} else if _, ok := st.Underlying().(*types.Basic); !ok {
					return false
				}
			}
		}
		return m.calm(x.Left) && m.calm(x.Right)
	case *gnolang.CallExpr:
		if n := m.t.ti.builtin(x.Func); n != "len" && n != "cap" {
			if _, basic := underlying(typ).(*types.Basic); !basic || !m.t.ti.denotesType(x.Func.GetSpan()) {
				return false
			}
		}
		return len(x.Args) == 1 && m.calm(x.Args[0])
	case *gnolang.SelectorExpr:
		from := m.t.ti.at(x.X.GetSpan())
		if n, ok := x.X.(*gnolang.NameExpr); ok && string(n.Name) == m.slot && from != nil {
			from = deref(from)
		}
		st, ok := underlying(from).(*types.Struct)
		if !ok {
			return false
		}
		for i := range st.NumFields() { // its own field, not one behind an embedded pointer
			if st.Field(i).Name() == string(x.Sel) {
				return m.calm(x.X)
			}
		}
	default:
		unlisted(x, 0) // false: it may panic
	}
	return false
}
