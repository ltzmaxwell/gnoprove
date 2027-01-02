package main

// `a, b = x, y` where the targets and the values share memory. The VM finds
// every target first, so a part of a struct or array that an earlier target
// replaces is written into the old one and lost. It copies a struct or array
// on the right only when its own turn to be stored comes, so the copy holds
// what the earlier targets wrote. Both are refused by name.

import (
	"go/ast"
	"go/types"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// place is where an expression's value sits: a variable, or what a pointer or
// slice reaches, then the fields and elements walked to it inside that value.
type place struct {
	root  types.Object // nil when a pointer, slice, map or call gives it
	inMap bool         // a map's element: nothing points into it
	field bool         // one field straight through a pointer, as in p.f
	steps []string
	typs  []types.Type // the type at the root, then after each step
}

func (p place) typ() types.Type { return p.typs[len(p.typs)-1] }

func placeOf(e ast.Expr, info *types.Info) place {
	at := func() place { return place{typs: []types.Type{nonNil(info.TypeOf(e))}} }
	// into is x's value, through a pointer when x is one.
	into := func(x ast.Expr) place {
		if ptr, ok := nonNil(info.TypeOf(x)).Underlying().(*types.Pointer); ok {
			return place{typs: []types.Type{ptr.Elem()}}
		}
		return placeOf(x, info)
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		p := at()
		p.root = info.ObjectOf(x)
		return p
	case *ast.SelectorExpr:
		sel := info.Selections[x]
		if sel == nil {
			p := at()
			p.root = info.Uses[x.Sel]
			return p
		}
		p := into(x.X)
		_, ptr := nonNil(info.TypeOf(x.X)).Underlying().(*types.Pointer)
		p.field = ptr && len(sel.Index()) == 1
		for _, i := range sel.Index() {
			if ptr, ok := p.typ().Underlying().(*types.Pointer); ok {
				p = place{typs: []types.Type{ptr.Elem()}}
			}
			st, ok := p.typ().Underlying().(*types.Struct)
			if !ok || i >= st.NumFields() {
				return at()
			}
			p = p.step(st.Field(i).Name(), st.Field(i).Type())
		}
		return p
	case *ast.IndexExpr:
		switch nonNil(info.TypeOf(x.X)).Underlying().(type) {
		case *types.Map:
			p := at()
			p.inMap = true
			return p
		case *types.Array, *types.Pointer:
			step := "[]"
			if tv := info.Types[x.Index]; tv.Value != nil {
				step = "[" + tv.Value.ExactString() + "]"
			}
			p := into(x.X)
			p.field = false
			return p.step(step, nonNil(info.TypeOf(e)))
		}
	default:
		unlisted(x, 0) // somewhere, in no variable it can name
	}
	return at()
}

func (p place) step(name string, typ types.Type) place {
	p.steps = append(p.steps[:len(p.steps):len(p.steps)], name)
	p.typs = append(p.typs[:len(p.typs):len(p.typs)], typ)
	return p
}

// sameSteps: the shorter walk may be the start of the longer one.
func sameSteps(a, b []string) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] && a[i] != "[]" && b[i] != "[]" {
			return false
		}
	}
	return true
}

// apart: a and b are in memory that cannot be shared.
func (h *holds) apart(a, b place) bool {
	if a.inMap || b.inMap || a.root != nil && b.root != nil && a.root != b.root {
		return true
	}
	own := func(o types.Object) bool {
		v, ok := o.(*types.Var)
		_, held := h.at[o]
		return ok && !held && !isPkgLevel(v)
	}
	return a.root != b.root && (own(a.root) || own(b.root))
}

// writesInto: storing to l changes a part of the value at whole, not all of it.
func (h *holds) writesInto(l, whole place) bool {
	if h.apart(l, whole) {
		return false
	}
	if l.root != nil && l.root == whole.root {
		return len(l.steps) > len(whole.steps) && sameSteps(l.steps, whole.steps)
	}
	return hasPart(whole.typ(), l.typ())
}

// lost: l is a part of the struct or array that whole's store replaces.
func (h *holds) lost(whole, l place) bool {
	if h.apart(whole, l) {
		return false
	}
	if l.root != nil && l.root == whole.root {
		return len(l.steps) > len(whole.steps) && sameSteps(l.steps, whole.steps)
	}
	// p.f is found again through p, so it lands in the new struct.
	if l.field && len(l.steps) == 1 && types.Identical(l.typs[0], whole.typ()) {
		return false
	}
	for _, t := range l.typs[:len(l.typs)-1] {
		if types.Identical(t, whole.typ()) || hasPart(whole.typ(), t) {
			return true
		}
	}
	return false
}

// hasPart: a value of type whole holds one of type part inside it.
func hasPart(whole, part types.Type) bool {
	in := func(t types.Type) bool { return types.Identical(t.Underlying(), part.Underlying()) || hasPart(t, part) }
	switch u := whole.Underlying().(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if in(u.Field(i).Type()) {
				return true
			}
		}
	case *types.Array:
		return in(u.Elem())
	}
	return false
}

// refuseOverlap refuses a simultaneous assignment whose stores meet: see the
// top of this file.
func (t *translator) refuseOverlap(x *gnolang.AssignStmt) bool {
	if len(x.Lhs) < 2 || t.ti == nil || t.ti.goInfo == nil {
		return false
	}
	h, info := t.fileHolds(), t.ti.goInfo
	as := h.assigns[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}]
	if as == nil || len(as.Lhs) != len(x.Lhs) {
		return false
	}
	targets := make([]place, len(as.Lhs))
	for i, l := range as.Lhs {
		targets[i] = placeOf(l, info)
		if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
			targets[i] = place{inMap: true, typs: []types.Type{types.Typ[types.Invalid]}}
		}
	}
	for i := range as.Lhs {
		for j := range as.Lhs[:i] {
			if isPlainPlace(targets[j].typ()) && h.lost(targets[j], targets[i]) {
				t.errorf(x.GetSpan(), "assigning %s and then its part %s in one assignment is unsupported: the Gno VM finds both places first, so the second write goes into the replaced value and is lost (use two assignments)", exprSrc(x.Lhs[j]), exprSrc(x.Lhs[i]))
				return true
			}
			if what := t.copiedLate(x, as, i, targets[j]); what != "" {
				t.errorf(x.GetSpan(), "writing %s before %s is copied in one assignment is unsupported: the Gno VM copies a struct or array only when it is stored, so the copy holds the new value (copy it on its own line first)", exprSrc(x.Lhs[j]), what)
				return true
			}
		}
	}
	return false
}

// copiedLate is the i-th value, or the key it is stored under, when it is a
// struct or array that the store to l changes before it is copied.
func (t *translator) copiedLate(x *gnolang.AssignStmt, as *ast.AssignStmt, i int, l place) string {
	h, info := t.fileHolds(), t.ti.goInfo
	late := func(e ast.Expr) bool {
		e = ast.Unparen(e)
		for { // a conversion copies nothing
			c, ok := e.(*ast.CallExpr)
			if !ok || len(c.Args) != 1 || !info.Types[c.Fun].IsType() {
				break
			}
			e = ast.Unparen(c.Args[0])
		}
		p := placeOf(e, info)
		if !isPlainPlace(p.typ()) || !h.writesInto(l, p) {
			return false
		}
		switch c := e.(type) {
		case *ast.CompositeLit:
			return false
		case *ast.CallExpr:
			s := newWriteScan(t.ti, t.ti.codeIndexOf(), false, true)
			return !s.freshCall(c, map[ast.Node]bool{})
		default:
			unlisted(e, 0) // true: the caller refuses it
		}
		return true
	}
	if ix, ok := as.Lhs[i].(*ast.IndexExpr); ok && isMapType(info.TypeOf(ix.X)) && late(ix.Index) {
		return exprSrc(x.Lhs[i].(*gnolang.IndexExpr).Index)
	}
	if len(as.Rhs) == len(as.Lhs) {
		if late(as.Rhs[i]) {
			return exprSrc(x.Rhs[i])
		}
		return ""
	}
	c, ok := ast.Unparen(as.Rhs[0]).(*ast.CallExpr)
	if !ok {
		return ""
	}
	res, ok := info.TypeOf(c).(*types.Tuple)
	if !ok || i >= res.Len() || !isPlainPlace(res.At(i).Type()) || !h.writesInto(l, place{typs: []types.Type{res.At(i).Type()}}) {
		return ""
	}
	s := newWriteScan(t.ti, t.ti.codeIndexOf(), false, true)
	if s.freshCall(c, map[ast.Node]bool{}) {
		return ""
	}
	return exprSrc(x.Rhs[0])
}
