package main

// Two more places where the Gno VM keeps an old struct or array alive: a
// function hands back the struct it read, not a copy, and a store into a part
// of a struct goes to the struct that stood there before the right side ran.

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

func isPlainPlace(typ types.Type) bool {
	switch typeUnder(typ).(type) {
	case *types.Struct, *types.Array:
		return true
	}
	return false
}

// alone: o is a function's own variable that no pointer or literal holds.
func (ix *codeIndex) alone(ti *typeIndex, o types.Object) bool {
	return ix.private(ti, o) && !ix.addr[o]
}

// private: alone, or a slice variable that is sliced: that shares its cells, not it.
func (ix *codeIndex) private(ti *typeIndex, o types.Object) bool {
	if ix.captured == nil {
		ix.captured = map[types.Object]bool{}
		for lit := range ix.lits {
			ast.Inspect(lit, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					if v, ok := ti.objectOf(id).(*types.Var); ok && (v.Pos() < lit.Pos() || v.Pos() > lit.End()) {
						ix.captured[v] = true
					}
				}
				return true
			})
		}
	}
	v, ok := o.(*types.Var)
	return ok && !isPkgLevel(v) && !ix.pointed[v] && !ix.captured[v]
}

// sharesPlace: the struct or array op gives is still the one some place holds.
func (t *translator) sharesPlace(op gnolang.Expr) bool {
	if op == nil || t.ti == nil {
		return false
	}
	place := op
	for {
		if c, ok := place.(*gnolang.CallExpr); ok && len(c.Args) == 1 && t.ti.denotesType(c.Func.GetSpan()) {
			place = c.Args[0] // a conversion copies nothing
			continue
		}
		if a, ok := place.(*gnolang.TypeAssertExpr); ok {
			place = a.X
			continue
		}
		break
	}
	typ := t.ti.at(place.GetSpan())
	switch x := place.(type) {
	case *gnolang.CallExpr:
		if typ == nil || !isPlainPlace(typ) && !types.IsInterface(typ) || t.ti.builtin(x.Func) != "" {
			return false
		}
		call := t.fileHolds().calls[spanKey(x.GetSpan())]
		if call == nil {
			return isPlainPlace(typ)
		}
		s := newWriteScan(t.ti, t.ti.codeIndexOf(), false, true)
		return !s.freshCall(call, map[ast.Node]bool{})
	case *gnolang.NameExpr, *gnolang.SelectorExpr, *gnolang.IndexExpr, *gnolang.StarExpr:
		return isPlainPlace(typ) && !t.unheldLocal(place)
	case *gnolang.CompositeLitExpr, *gnolang.FuncLitExpr: // new
	case *gnolang.RefExpr, *gnolang.SliceExpr: // no struct or array: what it leads to is not copied
	default:
		unlisted(place, kValue) // a number, a string or a bool
	}
	return false
}

func spanKey(s gnolang.Span) [4]int {
	return [4]int{s.Pos.Line, s.Pos.Column, s.End.Line, s.End.Column}
}

// freshCall: every body x may run gives back a struct nothing else holds.
func (s *writeScan) freshCall(x *ast.CallExpr, seen map[ast.Node]bool) bool {
	cs, all := s.callees(x)
	if !all && !(len(cs) == 1 && cs[0].native()) {
		// An unknown body's interface result is a value no contract describes.
		typ := s.ti.typeOfAST(x)
		return typ != nil && types.IsInterface(typ)
	}
	for _, c := range cs {
		if c.unit == nil || seen[c.unit.node] {
			continue
		}
		seen[c.unit.node] = true
		if !s.freshResults(c.unit, seen) {
			return false
		}
	}
	return true
}

// native: the function has no Gno body, so what it gives back is new.
func (c callee) native() bool {
	return c.unit == nil && c.fn != nil && c.fn.Pkg() != nil && !isRealmPath(c.fn.Pkg().Path()) && !isLibPath(c.fn.Pkg().Path()) &&
		(c.fn.Type().(*types.Signature).Recv() == nil || !types.IsInterface(c.fn.Type().(*types.Signature).Recv().Type()))
}

func (s *writeScan) freshResults(u *codeUnit, seen map[ast.Node]bool) bool {
	fresh := true
	ast.Inspect(u.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			for _, r := range x.Results {
				fresh = fresh && s.freshExpr(r, seen)
			}
			if len(x.Results) == 0 {
				for _, o := range paramObjs(s.ti, u.typ.Results) {
					fresh = fresh && (o == nil || !isPlainPlace(o.Type()) || s.ix.alone(s.ti, o))
				}
			}
		case *ast.CallExpr: // hands to what it calls, not to this function's caller
		default:
			unlisted(n, kHands) // only a return hands something back
		}
		return fresh
	})
	return fresh
}

func (s *writeScan) freshExpr(e ast.Expr, seen map[ast.Node]bool) bool {
	e = ast.Unparen(e)
	if x, ok := e.(*ast.TypeAssertExpr); ok {
		return s.freshExpr(x.X, seen)
	}
	typ := s.ti.typeOfAST(e)
	switch x := e.(type) {
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		if s.ti.isTypeAST(x.Fun) && len(x.Args) == 1 {
			return s.freshExpr(x.Args[0], seen)
		}
		if typ != nil && !isPlainPlace(typ) && !types.IsInterface(typ) || s.ti.builtinAST(x.Fun) != "" {
			return true
		}
		return s.freshCall(x, seen)
	default:
		unlisted(e, 0) // new, just below, only when it is no struct or array or the function's own
	}
	return typ != nil && !isPlainPlace(typ) || s.ix.alone(s.ti, s.ti.direct(e))
}

// refuseSharedReturn refuses to return a struct another place holds from a
// function that defers: the VM's caller copies it only after the defers ran,
// and a named result is that same struct.
func (t *translator) refuseSharedReturn(x *gnolang.ReturnStmt) bool {
	if t.ti == nil || t.ti.goInfo == nil {
		return false
	}
	ft := t.fileHolds().deferring[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}]
	if ft == nil {
		return false
	}
	own := paramObjs(t.ti, ft.Results)
	for i, r := range x.Results {
		if n, ok := r.(*gnolang.NameExpr); ok && i < len(own) && own[i] != nil {
			if t.fileHolds().ident[[2]int{n.GetSpan().Pos.Line, n.GetSpan().Pos.Column}] == own[i] {
				continue // the result itself
			}
		}
		if t.sharesPlace(r) {
			t.errorf(r.GetSpan(), "returning %s from a function with a defer is unsupported: the Gno VM copies a struct or array only after the deferred calls, so it sees what they change (copy it into a new variable first and return that)", exprSrc(r))
			return true
		}
	}
	return false
}

// refuseStaleTarget refuses `p.In.X = f()` when f may assign a whole struct
// over p.In: the VM found p.In first, and stores into the one f threw away.
func (t *translator) refuseStaleTarget(x *gnolang.AssignStmt) bool {
	if x.Op == gnolang.DEFINE || t.ti == nil || t.ti.goInfo == nil {
		return false
	}
	as := t.fileHolds().assigns[[2]int{x.GetSpan().Pos.Line, x.GetSpan().Pos.Column}]
	if as == nil {
		return false
	}
	ix := t.ti.codeIndexOf()
	for _, l := range as.Lhs {
		var in ast.Expr
		switch l := ast.Unparen(l).(type) {
		case *ast.SelectorExpr:
			in = l.X
			if s := t.ti.goInfo.Selections[l]; s != nil && len(s.Index()) > 1 {
				if path := embedPathOf(s); len(path) > 0 && isPlainPlace(path[len(path)-1].Type()) {
					if who := t.replacer(as, path[len(path)-1].Type()); who != "" {
						return t.staleTarget(x, l, who)
					}
				}
			}
		case *ast.IndexExpr:
			in = l.X
		case *ast.Ident, *ast.StarExpr: // a whole place, not a part of one
		default:
			unlisted(l, kAny) // nothing else is a place to write to
		}
		if in == nil || !isPlainPlace(t.ti.typeOfAST(in)) || ix.alone(t.ti, t.ti.direct(in)) {
			continue
		}
		if who := t.replacer(as, t.ti.typeOfAST(in)); who != "" {
			return t.staleTarget(x, in, who)
		}
	}
	return false
}

func (t *translator) staleTarget(x *gnolang.AssignStmt, in ast.Expr, who string) bool {
	t.errorf(x.GetSpan(), "storing into a part of %s is unsupported here: %s may assign a whole new value over it, and the Gno VM then stores into the old one (compute the right side on its own line first)", types.ExprString(in), who)
	return true
}

// replacer is a call under n that may assign a whole value over a place that
// has a typ inside it, "" when none may.
func (t *translator) replacer(n ast.Node, typ types.Type) string {
	s := newWriteScan(t.ti, t.ti.codeIndexOf(), false, true)
	who := ""
	ast.Inspect(n, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || who != "" {
			_, lit := n.(*ast.FuncLit)
			return who == "" && !lit
		}
		if s.callReplaces(call, typ, map[ast.Node]bool{}) {
			who = types.ExprString(call)
		}
		return who == ""
	})
	return who
}

func (s *writeScan) callReplaces(x *ast.CallExpr, typ types.Type, seen map[ast.Node]bool) bool {
	if s.ti.isTypeAST(x.Fun) {
		return false
	}
	switch b := s.ti.builtinAST(x.Fun); b {
	case "":
	case "append", "copy", "clear":
		sl, ok := typeUnder(s.ti.typeOfAST(x.Args[0])).(*types.Slice)
		return ok && hasInside(sl.Elem(), typ)
	case "print", "println":
		return slices.ContainsFunc(s.ti.printed(x), func(c *ast.CallExpr) bool { return s.callReplaces(c, typ, seen) })
	default:
		return false
	}
	cs, all := s.callees(x)
	for _, c := range cs {
		if c.unit != nil && s.unitReplaces(c.unit, typ, seen) {
			return true
		}
	}
	if all || len(cs) == 1 && cs[0].native() {
		return false
	}
	// Code not read here: it may write what it is handed, or call back in.
	for _, a := range x.Args {
		if at := s.ti.typeOfAST(a); at == nil || !isRealmValueType(at) && mayLeadTo(at, typ, map[types.Type]bool{}) {
			return true
		}
	}
	for _, u := range s.ix.own {
		if s.unitReplaces(u, typ, seen) {
			return true
		}
	}
	return false
}

func (s *writeScan) unitReplaces(u *codeUnit, typ types.Type, seen map[ast.Node]bool) bool {
	if seen[u.node] {
		return false
	}
	seen[u.node] = true
	found := false
	over := func(l ast.Expr) {
		if id, ok := l.(*ast.Ident); l == nil || ok && id.Name == "_" {
			return
		}
		if lt := s.ti.typeOfAST(l); lt == nil || hasInside(lt, typ) {
			found = found || !s.ix.alone(s.ti, s.ti.direct(l))
		}
	}
	ast.Inspect(u.body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false // walked where it is called
		case *ast.AssignStmt:
			if x.Tok != token.DEFINE {
				for _, l := range x.Lhs {
					over(l)
				}
			}
		case *ast.RangeStmt:
			if x.Tok == token.ASSIGN {
				over(x.Key)
				over(x.Value)
			}
		case *ast.CallExpr:
			found = found || s.callReplaces(x, typ, seen)
		case *ast.IncDecStmt: // a number, never a struct or an array
		default:
			unlisted(n, kWrites) // only what writes over a place matters; the parts are visited
		}
		return !found
	})
	return found
}

// hasInside: a value of typ is, or holds inline, one of type part.
func hasInside(typ, part types.Type) bool {
	if typ == nil || types.Identical(typeUnder(typ), typeUnder(part)) {
		return true
	}
	switch u := typeUnder(typ).(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if hasInside(u.Field(i).Type(), part) {
				return true
			}
		}
	case *types.Array:
		return hasInside(u.Elem(), part)
	}
	return false
}

// mayLeadTo: code handed a value of typ may reach a place that has a part inside.
func mayLeadTo(typ, part types.Type, seen map[types.Type]bool) bool {
	if typ == nil {
		return true
	}
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typeUnder(typ).(type) {
	case *types.Interface:
		return true
	case *types.Pointer:
		return hasInside(u.Elem(), part) || mayLeadTo(u.Elem(), part, seen)
	case *types.Slice:
		return hasInside(u.Elem(), part) || mayLeadTo(u.Elem(), part, seen)
	case *types.Map:
		return mayLeadTo(u.Key(), part, seen) || mayLeadTo(u.Elem(), part, seen)
	case *types.Array:
		return mayLeadTo(u.Elem(), part, seen)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if mayLeadTo(u.Field(i).Type(), part, seen) {
				return true
			}
		}
	}
	return false
}
