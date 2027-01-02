package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// Lists of objects that grow. append may move such a list, and then the old
// array and the new one hold the same objects: two holders. So where a package
// adds to a list of objects, every list of that type must have one name: what
// reads it stands in one of the forms of growing.use, or is outside.

type growing struct {
	r       *ranger
	elems   []types.Type          // what the lists that grow hold
	adds    map[*types.Func]bool  // adds to a list of objects, itself or through a call
	parents map[ast.Node]ast.Node // of the function being read
	params  map[types.Object]bool
	results map[types.Object]bool
	pointed map[types.Object]bool
	body    *ast.BlockStmt
}

// growing reads a package for lists of objects that grow.
func (r *ranger) growing(files []*ast.File) {
	g := &growing{r: r, adds: map[*types.Func]bool{}}
	calls := map[*types.Func][]*types.Func{}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, _ := d.(*ast.FuncDecl)
			var fn *types.Func
			if fd != nil {
				fn, _ = r.c.info.Defs[fd.Name].(*types.Func)
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if x, ok := n.(*ast.CallExpr); ok {
					if g.adding(x) {
						g.elems = append(g.elems, listOf(r.c.info.TypeOf(x)))
						g.adds[fn] = true
					} else if to := g.callee(x); to != nil {
						calls[fn] = append(calls[fn], to)
					}
				}
				return true
			})
		}
	}
	if len(g.elems) == 0 {
		return
	}
	for more := true; more; {
		more = false
		for fn, l := range calls {
			if !g.adds[fn] && slices.ContainsFunc(l, func(to *types.Func) bool { return g.adds[to] }) {
				g.adds[fn], more = true, true
			}
		}
	}
	for _, f := range files {
		for _, d := range f.Decls {
			g.declaration(d)
		}
	}
}

// listOf is what a list of objects holds, or nil.
func listOf(t types.Type) types.Type {
	if t != nil {
		if s, ok := t.Underlying().(*types.Slice); ok && isShared(s.Elem()) {
			return s.Elem()
		}
	}
	return nil
}

// adding: x is an append to a list of objects that stands somewhere.
func (g *growing) adding(x *ast.CallExpr) bool {
	return g.appends(x) && len(x.Args) > 0 && listOf(g.r.c.info.TypeOf(x)) != nil && !g.fresh(x.Args[0])
}

func (g *growing) appends(x *ast.CallExpr) bool { return g.builtin(x) == "append" }

func (g *growing) builtin(x *ast.CallExpr) string {
	id, _ := ast.Unparen(x.Fun).(*ast.Ident)
	if id == nil {
		return ""
	}
	return builtinObject(g.r.c.info.Uses[id])
}

// fresh: e makes a list that nothing else names.
func (g *growing) fresh(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.Ident:
		return g.r.c.info.Types[x].IsNil()
	case *ast.CallExpr:
		if g.r.c.info.Types[ast.Unparen(x.Fun)].IsType() {
			return len(x.Args) == 1 && g.fresh(x.Args[0])
		}
		return g.builtin(x) == "make" || g.appends(x) && len(x.Args) > 0 && g.fresh(x.Args[0])
	default:
		unlisted(x, 0) // false: counted as growing what something else holds
	}
	return false
}

// callee is the function of this package that x calls.
func (g *growing) callee(x *ast.CallExpr) *types.Func {
	var o types.Object
	switch f := ast.Unparen(x.Fun).(type) {
	case *ast.Ident:
		o = g.r.c.info.Uses[f]
	case *ast.SelectorExpr:
		o = g.r.c.info.Uses[f.Sel]
	default:
		unlisted(f, 0) // a conversion, or a function value, which call puts outside
	}
	if fn, ok := o.(*types.Func); ok && fn.Pkg() == g.r.c.pkg && builtinObject(fn) == "" {
		return fn
	}
	return nil
}

// grows: t is a list of a type that the package adds to.
func (g *growing) grows(t types.Type) bool {
	e := listOf(t)
	return e != nil && slices.ContainsFunc(g.elems, func(o types.Type) bool { return types.Identical(o, e) })
}

func (g *growing) declaration(d ast.Decl) {
	g.parents, g.body = map[ast.Node]ast.Node{}, nil
	g.params, g.results, g.pointed = map[types.Object]bool{}, map[types.Object]bool{}, nil
	if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
		sig := g.r.c.info.Defs[fd.Name].Type().(*types.Signature)
		if sig.Recv() != nil {
			g.params[sig.Recv()] = true
		}
		for v := range sig.Params().Variables() {
			g.params[v] = true
		}
		for v := range sig.Results().Variables() {
			g.results[v] = true
		}
		g.body, g.pointed = fd.Body, pointedIn(fd.Body, g.r.c.info)
	}
	var open []ast.Node
	ast.Inspect(d, func(n ast.Node) bool {
		if n == nil {
			open = open[:len(open)-1]
			return true
		}
		if len(open) > 0 {
			g.parents[n] = open[len(open)-1]
		}
		open = append(open, n)
		return true
	})
	ast.Inspect(d, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			if fn := g.callee(x); fn != nil && g.adds[fn] && g.reads(g.step(x)) {
				g.r.out(outHolders, x.Pos())
			}
		case *ast.RangeStmt: // each value is a second name
			if x.Value != nil && g.grows(g.r.c.info.TypeOf(x.Value)) {
				g.r.out(outHolders, x.Value.Pos())
			}
		case ast.Expr:
			if g.place(x) && !g.use(x) {
				g.r.out(outHolders, x.Pos())
			}
		default:
			unlisted(x, 0) // a statement reads a list only through its expressions
		}
		return true
	})
}

// place: e reads a list that grows where it stands.
func (g *growing) place(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		v, ok := g.r.c.info.Uses[x].(*types.Var)
		if s, sel := g.parents[x].(*ast.SelectorExpr); !ok || sel && s.Sel == x || v.IsField() {
			return false // the field's name alone
		}
	case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr:
		if g.r.c.info.Types[e].IsType() {
			return false
		}
	default:
		return false
	}
	return g.grows(g.r.c.info.TypeOf(e))
}

// reads: n reads a list that grows, and does not just name its place.
func (g *growing) reads(n ast.Node) (found bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if e, ok := n.(ast.Expr); ok && g.place(e) {
			u, ok := g.parents[e].(*ast.UnaryExpr)
			found = found || !ok || u.Op != token.AND
		}
		return !found
	})
	return
}

// step is the statement, or the head of one, that n stands in.
func (g *growing) step(n ast.Node) ast.Node {
	for {
		switch p := g.parents[n].(type) {
		case nil, *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.CaseClause:
			return n
		default:
			n = p
		}
	}
}

// use: the place e is read in a way that leaves the list with one name.
func (g *growing) use(e ast.Expr) bool {
	var n ast.Node = e
	cut := false
	for {
		switch p := g.parents[n].(type) {
		case *ast.ParenExpr:
			n = p
			continue
		case *ast.SliceExpr:
			if p.X != n {
				return false
			}
			n, cut = p, true
			continue
		case *ast.IndexExpr:
			return p.X == n
		case *ast.UnaryExpr:
			return p.Op == token.AND && !cut // the same place by another way
		case *ast.SelectorExpr: // a method of the list
			c, ok := g.parents[p].(*ast.CallExpr)
			return ok && c.Fun == ast.Expr(p) && g.lends(c)
		case *ast.BinaryExpr:
			return true // nil is all a list compares with
		case *ast.RangeStmt:
			return p.X == n && !g.addsIn(p.Body)
		case *ast.CallExpr:
			if g.r.c.info.Types[ast.Unparen(p.Fun)].IsType() {
				n = p
				continue
			}
			switch name := g.builtin(p); {
			case name == "len" || name == "cap":
				return true
			case name == "append" && p.Args[0] == n:
				for g.parents[p] != nil { // append(append(l, a), b)
					up, ok := g.parents[p].(*ast.CallExpr)
					if !ok || !g.appends(up) || up.Args[0] != ast.Expr(p) {
						break
					}
					p = up
				}
				return g.back(e, p) || !cut && g.moved(e)
			case name == "append":
				return !p.Ellipsis.IsValid() && !cut && g.moved(e)
			case name != "":
				return false
			}
			return g.callee(p) != nil && g.lends(p)
		case *ast.AssignStmt:
			if slices.Contains(p.Lhs, n.(ast.Expr)) {
				return true
			}
			return g.back(e, n.(ast.Expr)) || g.dropped(p, n) || !cut && g.moved(e)
		case *ast.ValueSpec, *ast.KeyValueExpr, *ast.CompositeLit, *ast.ReturnStmt:
			return !cut && g.moved(e)
		default:
			return false
		}
	}
}

// lends: the function that x calls adds to no list.
func (g *growing) lends(x *ast.CallExpr) bool {
	fn := g.callee(x)
	return fn != nil && !g.adds[fn]
}

// addsIn: n adds to a list of objects, itself or through a call.
func (g *growing) addsIn(n ast.Node) (found bool) {
	ast.Inspect(n, func(n ast.Node) bool {
		if x, ok := n.(*ast.CallExpr); ok {
			fn := g.callee(x)
			found = found || g.adding(x) || fn != nil && g.adds[fn]
		}
		return !found
	})
	return
}

// back: x, made from the list at e, is put where e is, and e is not the caller's.
func (g *growing) back(e, x ast.Expr) bool {
	for {
		p, ok := g.parents[x].(*ast.ParenExpr)
		if !ok {
			break
		}
		x = p
	}
	s, ok := g.parents[x].(*ast.AssignStmt)
	if !ok || len(s.Lhs) != len(s.Rhs) || s.Tok != token.ASSIGN {
		return false
	}
	if g.given(e) {
		return false
	}
	return g.samePlace(e, s.Lhs[slices.Index(s.Rhs, x)])
}

// given: the place e is a parameter, or inside one that is a struct or an array:
// the caller still has the list.
func (g *growing) given(e ast.Expr) bool {
	for {
		switch x := ast.Unparen(e).(type) {
		case *ast.Ident:
			return g.params[g.r.c.info.Uses[x]]
		case *ast.SelectorExpr:
			if s := g.r.c.info.Selections[x]; s == nil || s.Indirect() {
				return false
			}
			e = x.X
		case *ast.IndexExpr:
			if _, ok := g.r.c.info.TypeOf(x.X).Underlying().(*types.Array); !ok {
				return false
			}
			e = x.X
		default:
			return false
		}
	}
}

func (g *growing) dropped(s *ast.AssignStmt, n ast.Node) bool {
	i := slices.Index(s.Rhs, n.(ast.Expr))
	if len(s.Lhs) != len(s.Rhs) || i < 0 {
		return false
	}
	id, ok := s.Lhs[i].(*ast.Ident)
	return ok && id.Name == "_"
}

// samePlace: a and b are written alike, name the same things and call nothing.
func (g *growing) samePlace(a, b ast.Expr) bool {
	names := func(e ast.Expr) (l []types.Object) {
		ast.Inspect(e, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				l = append(l, g.r.c.info.Uses[id])
			}
			return true
		})
		return
	}
	return placeAgain(a, b) && slices.Equal(names(a), names(b))
}

// moved: e is a local variable that nothing reads any more.
func (g *growing) moved(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok || g.body == nil {
		return false
	}
	v := g.r.c.info.Uses[id]
	if g.params[v] || g.pointed[v] || v.Pos() < g.body.Pos() && !g.results[v] || v.Pos() > g.body.End() {
		return false
	}
	var in ast.Node = g.body
	up := g.parents[e]
	for up != nil && up != ast.Node(g.body) {
		switch s := up.(type) {
		case *ast.ReturnStmt:
			in = s
		case *ast.ForStmt:
			if in == ast.Node(g.body) && (v.Pos() < s.Body.Pos() || v.Pos() > s.End()) {
				return false // read again the next time round
			}
		case *ast.RangeStmt:
			if in == ast.Node(g.body) && (v.Pos() < s.Pos() || v.Pos() > s.End()) {
				return false
			}
		case *ast.FuncLit, *ast.LabeledStmt, *ast.DeferStmt:
			return false // may run again, or later
		default:
			unlisted(s, kLoops|kJumps) // runs at most once, in the order of the lines
		}
		up = g.parents[up]
	}
	if g.results[v] && in == ast.Node(g.body) {
		return false // a plain return reads it
	}
	later := false
	ast.Inspect(in, func(n ast.Node) bool {
		if x, ok := n.(*ast.Ident); ok && x.Pos() > e.Pos() && g.r.c.info.Uses[x] == v {
			later = true
		}
		return !later
	})
	return !later
}
