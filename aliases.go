package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// aliasing answers, for one package, which of its variables may reach the
// object some expression writes: a name says nothing once `x := m` ran.
type aliasing struct {
	info      *types.Info
	pkg       *types.Package
	loose     map[*types.Var]bool // its object may have another name
	addressed map[string]bool     // package variables whose address is taken
}

func newAliasing(files []*ast.File, info *types.Info, pkg *types.Package) *aliasing {
	a := &aliasing{info, pkg, map[*types.Var]bool{}, map[string]bool{}}
	for _, o := range info.Implicits { // the variable of a type switch
		if v, ok := o.(*types.Var); ok {
			a.loose[v] = true
		}
	}
	for _, f := range files {
		var up []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				up = up[:len(up)-1]
				return true
			}
			for _, w := range writeSites(n, info) {
				if _, assign := n.(*ast.AssignStmt); !assign {
					if v := a.rootVar(w); v != nil && a.isGlobal(v) {
						a.addressed[v.Name()] = true
					}
				}
			}
			if id, ok := n.(*ast.Ident); ok {
				v, _ := info.ObjectOf(id).(*types.Var)
				if v != nil && !v.IsField() && !a.ownUse(id, up) {
					a.loose[v] = true
				}
			}
			up = append(up, n)
			return true
		})
	}
	return a
}

func (a *aliasing) isGlobal(v *types.Var) bool { return a.pkg.Scope().Lookup(v.Name()) == v }

// rootVar is the variable a place starts at, nil when it starts at a call.
func (a *aliasing) rootVar(e ast.Expr) *types.Var {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.Ident:
			v, _ := a.info.Uses[x].(*types.Var)
			return v
		default:
			return nil
		}
	}
}

// ownUse: this use of id, under the nodes up, gives its object no second name
// and gives id no object that has one.
func (a *aliasing) ownUse(id *ast.Ident, up []ast.Node) bool {
	i := len(up) - 1
	for i >= 0 {
		if _, paren := up[i].(*ast.ParenExpr); !paren {
			break
		}
		i--
	}
	if i < 0 {
		return false
	}
	is := func(e ast.Expr) bool { return e != nil && ast.Unparen(e) == id }
	switch x := up[i].(type) {
	case *ast.IndexExpr:
		return is(x.X)
	case *ast.StarExpr:
		return true
	case *ast.SelectorExpr:
		s := a.info.Selections[x]
		return s != nil && s.Kind() == types.FieldVal
	case *ast.BinaryExpr:
		return x.Op == token.EQL || x.Op == token.NEQ
	case *ast.RangeStmt:
		return is(x.X)
	case *ast.CallExpr:
		fn := a.builtin(x)
		if fn == "" || is(x.Fun) {
			return false
		}
		if fn != "append" {
			return true // len, cap, copy, delete keep nothing
		}
		as, ok := up[max(i-1, 0)].(*ast.AssignStmt)
		return ok && is(x.Args[0]) && len(as.Lhs) == 1 && is2(as.Lhs[0], id.Name)
	case *ast.ValueSpec:
		for k, n := range x.Names {
			if n == id {
				return len(x.Values) == 0 || len(x.Values) == len(x.Names) && a.fresh(x.Values[k], id.Name)
			}
		}
	case *ast.AssignStmt:
		for k, l := range x.Lhs {
			if is(l) {
				return len(x.Lhs) == len(x.Rhs) && a.fresh(x.Rhs[k], id.Name)
			}
		}
	default:
		unlisted(x, 0) // false: the object may have a second name
	}
	return false
}

// builtin names the built-in function call calls, "" for any other call.
func (a *aliasing) builtin(call *ast.CallExpr) string {
	fn, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok || !a.info.Types[call.Fun].IsBuiltin() {
		return ""
	}
	return builtinObject(a.info.Uses[fn])
}

func is2(e ast.Expr, name string) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == name
}

// fresh: e makes a new object, or grows the one name holds.
func (a *aliasing) fresh(e ast.Expr, name string) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.UnaryExpr:
		_, lit := ast.Unparen(x.X).(*ast.CompositeLit)
		return x.Op == token.AND && lit
	case *ast.Ident:
		return a.info.Types[x].IsNil()
	case *ast.CallExpr:
		if a.info.Types[x.Fun].IsType() {
			return len(x.Args) == 1 && a.fresh(x.Args[0], name) // []string(nil)
		}
		fn := a.builtin(x)
		return fn == "make" || fn == "new" || fn == "append" && (is2(x.Args[0], name) || a.fresh(x.Args[0], name))
	default:
		unlisted(x, 0) // false: another name may hold it
	}
	return false
}

// through is the pointer, map or slice a write to the place e goes through,
// nil when e is a part of a variable itself.
func (a *aliasing) through(e ast.Expr) ast.Expr {
	for {
		var base ast.Expr
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
			continue
		case *ast.StarExpr:
			return x.X
		case *ast.IndexExpr:
			base = x.X
		case *ast.SelectorExpr:
			base = x.X
		default:
			return nil
		}
		if sharesState(a.info.TypeOf(base)) {
			return base
		}
		e = base
	}
}

// reach calls note on each package variable, and field on each "T.f" of the
// package's structs, that may hold or be the object the handle h refers to.
func (a *aliasing) reach(h ast.Expr, note, field func(string)) {
	want := a.info.TypeOf(h)
	if h == nil || want == nil {
		return
	}
	if id, ok := ast.Unparen(h).(*ast.Ident); ok {
		if v, ok := a.info.Uses[id].(*types.Var); ok && !a.loose[v] {
			return // its object has no other name
		}
	} else if a.fresh(h, "") {
		return
	}
	same := func(typ types.Type) bool {
		if i, ok := typ.Underlying().(*types.Interface); ok {
			return types.Implements(want, i)
		}
		return types.Identical(typ.Underlying(), want.Underlying())
	}
	var part types.Type // what h points at, inside a variable
	switch u := want.Underlying().(type) {
	case *types.Pointer:
		part = u.Elem()
	case *types.Slice:
		part = u.Elem()
	}
	scope := a.pkg.Scope()
	for _, n := range scope.Names() {
		switch o := scope.Lookup(n).(type) {
		case *types.Var:
			if same(o.Type()) && !a.loose[o] {
				continue
			}
			if holdsType(o.Type(), same) || part != nil && a.addressed[n] &&
				holdsType(o.Type(), func(t types.Type) bool { return types.Identical(t, part) }) {
				note(n)
			}
		case *types.TypeName:
			st, ok := o.Type().Underlying().(*types.Struct)
			for i := 0; ok && i < st.NumFields(); i++ {
				if holdsType(st.Field(i).Type(), same) {
					field(n + "." + st.Field(i).Name())
				}
			}
		}
	}
}

// holdsType: typ, or anything reached from a value of it, is one want accepts.
func holdsType(typ types.Type, want func(types.Type) bool) bool {
	var seen []types.Type
	var in func(types.Type) bool
	in = func(h types.Type) bool {
		if h == nil || slices.Contains(seen, h) {
			return false
		}
		seen = append(seen, h)
		if want(h) {
			return true
		}
		switch u := h.Underlying().(type) {
		case *types.Pointer:
			return in(u.Elem())
		case *types.Slice:
			return in(u.Elem())
		case *types.Array:
			return in(u.Elem())
		case *types.Map:
			return in(u.Key()) || in(u.Elem())
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				if in(u.Field(i).Type()) {
					return true
				}
			}
		}
		return false
	}
	return in(typ)
}
