package main

// A package variable no other code gets a reference into. The type rule
// (typeout.go) puts a private []string out as soon as any entry takes a
// []string; this wins such a variable back when every mention of it is one of
// the few shapes below, and every value given to it is made on the spot.

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// isTempCell: a call's result, or a numbered temporary.
func isTempCell(c string) bool {
	n, ok := strings.CutPrefix(c, "t")
	return strings.HasPrefix(c, "call:") || ok && n != "" && strings.Trim(n, "0123456789") == ""
}

// onlyConfined: every place that holds the object is a confined variable. The
// temporaries on the way are parts of the value given to it.
func (o *typeOut) onlyConfined(obj string, cells []string) bool {
	if g, ok := strings.CutPrefix(obj, "gv:"); ok {
		return !strings.Contains(g, ".") && o.confined(g)
	}
	held := false
	for _, c := range cells {
		if g, ok := strings.CutPrefix(c, "var:"); ok && !strings.Contains(g, ".") {
			if !o.confined(g) {
				return false
			}
			held = true
		} else if !isTempCell(c) {
			return false
		}
	}
	return held
}

func (o *typeOut) confined(name string) bool {
	yes, ok := o.closed[name]
	if !ok {
		v, _ := o.ti.pkg.Scope().Lookup(name).(*types.Var)
		yes = v != nil && !v.Exported() && o.unknown == "" && o.confinedVar(v)
		o.closed[name] = yes
	}
	return yes
}

func (o *typeOut) confinedVar(v *types.Var) bool {
	region, ok := o.region(v.Type())
	if !ok {
		return false
	}
	for _, f := range o.ti.goFiles {
		if f.Name.Name != o.ti.pkg.Name() {
			continue
		}
		var up []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				up = up[:len(up)-1]
				return true
			}
			if id, isID := n.(*ast.Ident); isID && o.ti.objectOf(id) == v {
				ok = ok && o.harmless(v, id, up, region)
			}
			up = append(up, n)
			return true
		})
	}
	return ok
}

// region: the types of the references that lead to v's own storage: a slice's
// or map's own, or everything a library struct holds outside interfaces.
func (o *typeOut) region(typ types.Type) (out []types.Type, ok bool) {
	switch u := typeUnder(typ).(type) {
	case *types.Slice, *types.Map:
		return []types.Type{typ}, true
	case *types.Pointer:
		typ = u.Elem()
	}
	n, named := types.Unalias(typ).(*types.Named)
	if _, st := typeUnder(typ).(*types.Struct); !named || !st || n.Obj().Pkg() == nil || o.own(n.Obj().Pkg()) || isRealmPath(n.Obj().Pkg().Path()) {
		return nil, false
	}
	seen := map[string]bool{}
	ok = true
	var walk func(typ types.Type)
	walk = func(typ types.Type) {
		if seen[typeKey(typ)] {
			return
		}
		seen[typeKey(typ)] = true
		switch u := typ.Underlying().(type) {
		case *types.Pointer:
			out = append(out, typ)
			walk(u.Elem())
		case *types.Slice:
			out = append(out, typ)
			walk(u.Elem())
		case *types.Map:
			out = append(out, typ)
			walk(u.Key())
			walk(u.Elem())
		case *types.Array:
			walk(u.Elem())
		case *types.Struct:
			for i := range u.NumFields() {
				walk(u.Field(i).Type())
			}
		case *types.Signature:
			ok = false // its captures have no type
		case *types.Interface:
			if u.NumMethods() > 0 { // a library's own node interface; an any is a stored value
				for _, b := range o.putIn(typ) {
					walk(b)
				}
			}
		}
	}
	walk(types.NewPointer(typ))
	return out, ok
}

// leaks: the library function fn, called on or beside v, may hand out a
// reference into the region, or keep one in what it is given. Only library
// code runs on the region, so only what that code puts in an interface counts:
// a value it was given as an any is never part of the region.
func (o *typeOut) leaks(v *types.Var, region []types.Type, fn *types.Func, results bool) bool {
	in := o.libs[fn]
	if in == nil {
		in = &typeOut{ti: o.ti, ix: o.ix, own: o.own, inside: true, puts: map[string]map[string]types.Type{},
			how: map[string]string{}, vars: map[types.Object]string{}, cache: map[string]string{}}
		in.scan(o.ix.decls[fn])
		sig := fn.Type().(*types.Signature)
		in.reach(sig.Params(), "in")
		if results {
			in.reach(sig.Results(), "in")
		}
		for _, typ := range in.panics {
			in.reach(typ, "in")
		}
		in.settle()
		o.libs[fn] = in
	}
	for _, r := range region {
		if in.object(r) != "" {
			return true
		}
	}
	return in.vars[v] != ""
}

// libFunc: fn is library code with a body.
func (o *typeOut) libFunc(fn *types.Func) bool {
	return fn != nil && !isIfaceMethod(fn) && fn.Pkg() != nil && !o.own(fn.Pkg()) && !isRealmPath(fn.Pkg().Path()) && o.ix.decls[fn] != nil
}

// harmless: the mention id of v, below the nodes up, lets nothing into v's
// region out, and puts nothing shared in.
func (o *typeOut) harmless(v *types.Var, id *ast.Ident, up []ast.Node, region []types.Type) bool {
	var e ast.Node = id
	i := len(up) - 1
	climb := func() ast.Node {
		for ; i >= 0; i-- {
			if par, ok := up[i].(*ast.ParenExpr); ok {
				e = par
				continue
			}
			return up[i]
		}
		return nil
	}
	isV := func(x ast.Expr) bool {
		y, ok := ast.Unparen(x).(*ast.Ident)
		return ok && o.ti.objectOf(y) == v
	}
	par := climb()
	if sl, ok := par.(*ast.SliceExpr); ok && sl.X == e {
		if _, isSlice := typeUnder(v.Type()).(*types.Slice); !isSlice {
			return false
		}
		e, i = sl, i-1
		par = climb()
	}
	switch x := par.(type) {
	case *ast.ValueSpec:
		for j, n := range x.Names {
			if n == id {
				return len(x.Values) == 0 || len(x.Values) == len(x.Names) && o.fresh(v, region, x.Values[j])
			}
		}
	case *ast.AssignStmt:
		for j, l := range x.Lhs {
			if l == e {
				return x.Tok == token.ASSIGN && isV(l) && len(x.Lhs) == len(x.Rhs) && o.fresh(v, region, x.Rhs[j])
			}
		}
	case *ast.RangeStmt:
		_, isPtr := typeUnder(v.Type()).(*types.Pointer)
		return x.X == e && !isPtr
	case *ast.BinaryExpr:
		return x.Op == token.EQL || x.Op == token.NEQ
	case *ast.IndexExpr:
		return x.X == e && o.onlyRead(x, up[:i])
	case *ast.SelectorExpr:
		if x.X != e || i == 0 {
			return false
		}
		if call, ok := up[i-1].(*ast.CallExpr); ok && call.Fun == ast.Expr(x) {
			fn, _ := o.ti.objectOf(x.Sel).(*types.Func)
			return o.libFunc(fn) && !o.leaks(v, region, fn, true)
		}
		if f, ok := o.ti.objectOf(x.Sel).(*types.Var); ok && !holdsRef(f.Type()) {
			return o.onlyRead(x, up[:i])
		}
	case *ast.CallExpr:
		switch o.ti.builtinAST(x.Fun) {
		case "len", "cap", "delete", "copy":
			return true
		case "append":
			if x.Args[0] != e {
				return x.Ellipsis.IsValid() && len(x.Args) == 2 // its elements are copied
			}
			// append(v, ...) may keep v's storage: only v may get it
			if i > 0 {
				if as, ok := up[i-1].(*ast.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
					return as.Tok == token.ASSIGN && isV(as.Lhs[0]) && as.Rhs[0] == ast.Expr(x)
				}
			}
		}
	default:
		unlisted(x, 0) // false: the variable is not confined
	}
	return false
}

// onlyRead: the place e inside v's storage is read or assigned; no address of
// it is taken.
func (o *typeOut) onlyRead(e ast.Expr, up []ast.Node) bool {
	for i := len(up) - 1; i >= 0; i-- {
		switch x := up[i].(type) {
		case *ast.ParenExpr:
			e = x
			continue
		case *ast.UnaryExpr:
			return x.Op != token.AND
		case *ast.SliceExpr:
			_, arr := typeUnder(o.typ(e)).(*types.Array)
			return x.X != e || !arr
		case *ast.IndexExpr:
			if _, arr := typeUnder(o.typ(e)).(*types.Array); arr && x.X == e {
				e = x
				continue
			}
		case *ast.SelectorExpr:
			if isPointerType(o.typ(e)) {
				return true
			}
			if fn, ok := o.ti.objectOf(x.Sel).(*types.Func); ok {
				r := fn.Type().(*types.Signature).Recv()
				return r != nil && !isPointerType(r.Type())
			}
			e = x
			continue
		default:
			unlisted(x, 0) // true: it reads or writes e's value; only & and a method take an address
		}
		return true
	}
	return true
}

// fresh: e makes a new object that nothing else holds a reference into.
func (o *typeOut) fresh(v *types.Var, region []types.Type, e ast.Expr) bool {
	e = ast.Unparen(e)
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = ast.Unparen(u.X)
		if _, lit := e.(*ast.CompositeLit); !lit {
			return false
		}
	}
	switch x := e.(type) {
	case *ast.Ident:
		_, isNil := o.ti.objectOf(x).(*types.Nil)
		return isNil
	case *ast.CompositeLit:
		if _, st := typeUnder(o.typ(x)).(*types.Struct); st {
			return len(x.Elts) == 0
		}
		return true
	case *ast.CallExpr:
		switch o.ti.builtinAST(x.Fun) {
		case "make", "new":
			return true
		case "append":
			if id, ok := ast.Unparen(x.Args[0]).(*ast.Ident); ok && o.ti.objectOf(id) == v {
				return true
			}
			if sl, ok := ast.Unparen(x.Args[0]).(*ast.SliceExpr); ok {
				id, ok := ast.Unparen(sl.X).(*ast.Ident)
				return ok && o.ti.objectOf(id) == v
			}
			return o.fresh(v, region, x.Args[0])
		}
		var fn *types.Func
		switch f := ast.Unparen(x.Fun).(type) {
		case *ast.Ident:
			fn, _ = o.ti.objectOf(f).(*types.Func)
		case *ast.SelectorExpr:
			fn, _ = o.ti.objectOf(f.Sel).(*types.Func)
		default:
			unlisted(f, 0) // no function known: not fresh
		}
		if !o.libFunc(fn) {
			return false
		}
		sig := fn.Type().(*types.Signature)
		return sig.Recv() == nil && sig.Results().Len() == 1 && !o.leaks(v, region, fn, false)
	default:
		unlisted(x, 0) // false: something else may hold it
	}
	return false
}
