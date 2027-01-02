package main

// Where the Gno VM parts from Go over a variable something else still holds:
// `:=` on a name already in scope makes a new variable, a struct or array in
// a list is copied only once the whole list is read, and a method value's
// copy of its receiver lives on from call to call. Each is refused by name.

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// holds is, for one file, where each local is first held by something that
// outlives the statement: its address, a slice of it, or a literal naming it.
type holds struct {
	ident map[[2]int]types.Object
	at    map[types.Object][2]int
	jumps bool // a goto may run a later hold first

	calls     map[[4]int]*ast.CallExpr
	assigns   map[[2]int]*ast.AssignStmt
	deferring map[[2]int]*ast.FuncType // returns of a function that defers
}

func (t *translator) fileHolds() *holds {
	if t.heldIn == nil {
		t.heldIn = map[*typeIndex]*holds{}
	}
	if h := t.heldIn[t.ti]; h != nil {
		return h
	}
	h := &holds{ident: map[[2]int]types.Object{}, at: map[types.Object][2]int{},
		calls: map[[4]int]*ast.CallExpr{}, assigns: map[[2]int]*ast.AssignStmt{}, deferring: map[[2]int]*ast.FuncType{}}
	t.heldIn[t.ti] = h
	ti := t.ti
	if ti == nil || ti.goInfo == nil {
		return h
	}
	pos := func(p token.Pos) [2]int {
		q := ti.goFset.PositionFor(p, false)
		return [2]int{q.Line, q.Column}
	}
	hold := func(o types.Object, p token.Pos) {
		if v, ok := o.(*types.Var); !ok || v.IsField() {
			return
		}
		if old, seen := h.at[o]; !seen || before(pos(p), old) {
			h.at[o] = pos(p)
		}
	}
	for _, f := range ti.goFiles {
		if filepath.Base(ti.goFset.PositionFor(f.Pos(), false).Filename) != ti.self {
			continue
		}
		// returns notes the returns of one function, when it defers.
		returns := func(ft *ast.FuncType, body *ast.BlockStmt) {
			var at [][2]int
			defers := false
			ast.Inspect(body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncLit:
					return false
				case *ast.DeferStmt:
					defers = true
				case *ast.ReturnStmt:
					at = append(at, pos(x.Pos()))
				case *ast.BranchStmt, *ast.LabeledStmt: // they stay in the function
				default:
					unlisted(n, kJumps) // only a defer or a return matters; the parts are visited
				}
				return true
			})
			for _, p := range at {
				if defers {
					h.deferring[p] = ft
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				if x.Body != nil {
					returns(x.Type, x.Body)
				}
			case *ast.CallExpr:
				a, b := pos(x.Pos()), pos(x.End())
				h.calls[[4]int{a[0], a[1], b[0], b[1]}] = x
			case *ast.AssignStmt:
				h.assigns[pos(x.Pos())] = x
			case *ast.Ident:
				if o := ti.goInfo.ObjectOf(x); o != nil {
					h.ident[pos(x.Pos())] = o
				}
			case *ast.BranchStmt:
				h.jumps = h.jumps || x.Tok == token.GOTO
			case *ast.FuncLit:
				returns(x.Type, x.Body)
				ast.Inspect(x, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if o := ti.goInfo.Uses[id]; o != nil && (o.Pos() < x.Pos() || o.Pos() > x.End()) {
							hold(o, x.Pos())
						}
					}
					return true
				})
			case *ast.ReturnStmt: // noted by returns, above
			default:
				unlisted(n, kHands|kRuns) // nothing else is asked for later; the parts are visited
			}
			switch n.(type) {
			case *ast.UnaryExpr, *ast.SliceExpr, *ast.SelectorExpr:
				for _, e := range writeSites(n, ti.goInfo) {
					if id := valueRoot(e, ti.goInfo); id != nil {
						hold(ti.goInfo.Uses[id], n.Pos())
					}
				}
			case *ast.Ident, *ast.ParenExpr, *ast.IndexExpr, *ast.StarExpr, *ast.TypeAssertExpr, *ast.CallExpr: // take no address
			default:
				unlisted(n, kLeads) // only &x, x[:] and x.M take an address; the parts are visited
			}
			return true
		})
	}
	return h
}

func before(a, b [2]int) bool { return a[0] < b[0] || a[0] == b[0] && a[1] < b[1] }

// valueRoot is the variable e is a part of, nil once e goes through a pointer,
// a slice or a map.
func valueRoot(e ast.Expr, info *types.Info) *ast.Ident {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.SelectorExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		default:
			return nil
		}
		switch nonNil(info.TypeOf(e)).(type) {
		case *types.Struct, *types.Array:
		default:
			return nil
		}
	}
}

// refuseHeldRedefine refuses `x, ok := f()` on an x already in scope that a
// pointer or literal holds by then: the VM leaves them the old variable.
func (t *translator) refuseHeldRedefine(x *gnolang.AssignStmt) bool {
	if x.Op != gnolang.DEFINE || len(x.Lhs) < 2 {
		return false
	}
	h, end := t.fileHolds(), x.GetSpan().End
	for _, l := range x.Lhs {
		n, ok := l.(*gnolang.NameExpr)
		if !ok || n.Name == "_" || !t.ti.redefines(n.GetSpan()) {
			continue
		}
		at, held := h.at[h.ident[[2]int{n.GetSpan().Pos.Line, n.GetSpan().Pos.Column}]]
		if held && (h.jumps || before(at, [2]int{end.Line, end.Column})) {
			t.errorf(n.GetSpan(), "`:=` on %s is unsupported here: it is already declared and held by a pointer or function literal (line %d), and the Gno VM makes a new variable that they do not see (declare the new names with var and assign with =)", n.Name, at[0])
			return true
		}
	}
	return false
}

// refuseLateRead refuses a struct or array op, a switch's tag, that a call in
// later may write: the VM copies op only once every operand is read, so it sees that write.
func (t *translator) refuseLateRead(op gnolang.Expr, later []gnolang.Expr) bool {
	if !t.sharesPlace(op) {
		return false
	}
	for _, l := range later {
		if l != nil && t.hasUserCall(l) {
			t.errorf(op.GetSpan(), "reading %s before the later %s is unsupported: the Gno VM copies a struct or array only once the whole list is read, so it sees what that call changes (copy it on its own line first)", exprSrc(op), exprSrc(l))
			return true
		}
	}
	return false
}

// unheldLocal: e is a local, or a part of one, that nothing else can write.
func (t *translator) unheldLocal(e gnolang.Expr) bool {
	for {
		switch x := e.(type) {
		case *gnolang.NameExpr:
			h := t.fileHolds()
			o := h.ident[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}]
			if o == nil || t.ti.isGlobal(x.GetSpan()) {
				return false
			}
			_, held := h.at[o]
			return !held
		case *gnolang.SelectorExpr:
			e = x.X
		case *gnolang.IndexExpr:
			e = x.X
		default:
			return false
		}
		switch nonNil(t.ti.at(e.GetSpan())).(type) {
		case *types.Struct, *types.Array:
		default:
			return false
		}
	}
}

// writesReceiver: the value-receiver method m assigns its receiver or lets
// something hold it. The VM keeps a method value's receiver between calls.
// Not mayWrite's question: that one follows references, and this copy may hold
// none.
func (t *translator) writesReceiver(m *types.Func) bool {
	sig, _ := m.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || t.ti == nil || t.ti.goInfo == nil {
		return true
	}
	for _, f := range t.ti.goFiles {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || t.ti.goInfo.Defs[fd.Name] != m {
				continue
			}
			wrote := false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				for _, e := range writeSites(n, t.ti.goInfo) {
					if id := valueRoot(e, t.ti.goInfo); id != nil && t.ti.goInfo.Uses[id] == sig.Recv() {
						wrote = true
					}
				}
				return !wrote
			})
			return wrote
		}
	}
	return true
}
