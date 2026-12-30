package main

// Fields that only ever lead to memory with the same owner as the struct they
// are in: avl's leftNode, say. A library's own code is all that can store in
// an unexported field, so that code decides it.

import (
	"go/ast"
	"go/token"
	"go/types"
)

// part is one value a variable or field is given: result i of e, or e when i < 0.
type part struct {
	e  ast.Expr
	i  int
	in *types.Func // the function around it, nil at the top of a file
	of ast.Expr    // the struct whose field it is given to
}

// sameFields answers sameOwner.
type sameFields struct {
	ti     *typeIndex
	vars   map[types.Object][]part // what each variable is given
	fields map[*types.Var][]part
	params map[types.Object]bool // a literal's parameters and results
	rets   map[*types.Func][]*ast.ReturnStmt
	copied []types.Type // struct and array types some code copies by value
	answer map[*types.Var]bool
}

func (ti *typeIndex) sameFieldsOf() *sameFields {
	if ti.same != nil {
		return ti.same
	}
	s := &sameFields{ti: ti, vars: map[types.Object][]part{}, fields: map[*types.Var][]part{}, params: map[types.Object]bool{}, rets: map[*types.Func][]*ast.ReturnStmt{}, answer: map[*types.Var]bool{}}
	ti.same = s
	for _, files := range ti.impAST {
		for _, f := range files {
			s.read(f)
		}
	}
	for _, f := range ti.goFiles {
		s.read(f)
	}
	return s
}

// read collects what f's code stores, returns and copies.
func (s *sameFields) read(f *ast.File) {
	for _, d := range f.Decls {
		var fn *types.Func
		if fd, ok := d.(*ast.FuncDecl); ok {
			fn, _ = s.ti.objectOf(fd.Name).(*types.Func)
		}
		s.body(d, fn)
	}
}

func (s *sameFields) body(d ast.Node, fn *types.Func) {
	give := func(l, r ast.Expr, i int) {
		switch l := ast.Unparen(l).(type) {
		case *ast.Ident:
			if o := s.ti.objectOf(l); o != nil {
				s.vars[o] = append(s.vars[o], part{r, i, fn, nil})
			}
		case *ast.SelectorExpr:
			if v, ok := s.ti.objectOf(l.Sel).(*types.Var); ok {
				if !s.plain(l) {
					r = nil
				}
				s.fields[v] = append(s.fields[v], part{r, i, fn, l.X})
			}
		}
	}
	giveAll := func(ls, rs []ast.Expr) {
		for i, l := range ls {
			switch {
			case len(ls) == len(rs):
				give(l, rs[i], -1)
			case len(rs) == 1:
				give(l, rs[0], i)
			}
		}
	}
	lits := 0
	alias := map[ast.Expr]bool{} // read in place, not copied
	place := func(e ast.Expr) {
		for {
			alias[e] = true
			p, ok := e.(*ast.ParenExpr)
			if !ok {
				return
			}
			e = p.X
		}
	}
	var walk func(n ast.Node) bool
	walk = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			for _, fls := range []*ast.FieldList{x.Type.Params, x.Type.Results} {
				for i := 0; fls != nil && i < len(fls.List); i++ {
					s.byValue(fls.List[i])
					for _, id := range fls.List[i].Names {
						s.params[s.ti.objectOf(id)] = true
					}
				}
			}
			lits++
			ast.Inspect(x.Body, walk)
			lits--
			return false
		case *ast.FuncDecl:
			for _, fl := range x.Type.Params.List {
				s.byValue(fl)
			}
			if x.Recv != nil {
				for _, fl := range x.Recv.List {
					s.byValue(fl)
				}
			}
			if x.Body != nil {
				ast.Inspect(x.Body, walk)
			}
			return false
		case *ast.GenDecl:
			if x.Tok != token.VAR {
				return false
			}
		case *ast.ValueSpec:
			ids := make([]ast.Expr, len(x.Names))
			for i, id := range x.Names {
				ids[i], alias[id] = id, true
			}
			giveAll(ids, x.Values)
		case *ast.AssignStmt:
			giveAll(x.Lhs, x.Rhs)
			for _, l := range x.Lhs {
				place(l)
			}
		case *ast.RangeStmt:
			for _, l := range []ast.Expr{x.Key, x.Value} {
				if l != nil {
					give(l, nil, -1)
				}
			}
		case *ast.ReturnStmt:
			if fn != nil && lits == 0 {
				s.rets[fn] = append(s.rets[fn], x)
			}
		case *ast.SelectorExpr:
			place(x.X)
			alias[x.Sel] = true
		case *ast.IndexExpr:
			place(x.X)
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				place(x.X)
				give(x.X, nil, -1)
			}
		case *ast.KeyValueExpr:
			alias[x.Key] = true
		case *ast.CompositeLit:
			if st, ok := typeUnder(s.ti.typeOfAST(x)).(*types.Struct); ok {
				for i, e := range x.Elts {
					var v *types.Var
					if kv, isKV := e.(*ast.KeyValueExpr); isKV {
						e = kv.Value
						if id, isID := kv.Key.(*ast.Ident); isID {
							for j := 0; j < st.NumFields(); j++ {
								if st.Field(j).Name() == id.Name {
									v = st.Field(j)
								}
							}
						}
					} else if i < st.NumFields() {
						v = st.Field(i)
					}
					s.fields[v] = append(s.fields[v], part{e, -1, fn, x})
				}
			}
		case *ast.CallExpr:
			if s.ti.isTypeAST(x.Fun) && len(x.Args) == 1 && isPointer(s.ti.typeOfAST(x.Args[0])) { // the same memory under another type's fields
				for _, typ := range []types.Type{s.ti.typeOfAST(x.Fun), s.ti.typeOfAST(x.Args[0])} {
					if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
						s.copies(ptr.Elem())
					}
				}
			}
			if name := s.ti.builtinAST(x.Fun); (name == "append" || name == "copy") && len(x.Args) > 0 {
				if sl, ok := typeUnder(s.ti.typeOfAST(x.Args[0])).(*types.Slice); ok {
					s.copies(sl.Elem())
				}
			}
		}
		if e, ok := n.(ast.Expr); ok && !alias[e] {
			switch x := e.(type) {
			case *ast.Ident:
				if _, isVar := s.ti.objectOf(x).(*types.Var); isVar {
					s.copies(s.ti.typeOfAST(x))
				}
			case *ast.SelectorExpr, *ast.IndexExpr, *ast.StarExpr, *ast.TypeAssertExpr, *ast.CallExpr:
				if !s.ti.isTypeAST(x) {
					s.copies(s.ti.typeOfAST(x))
				}
			}
		}
		return true
	}
	ast.Inspect(d, walk)
}

// plain: l names a field its base holds itself, not one an embedded field adds.
func (s *sameFields) plain(l *ast.SelectorExpr) bool {
	typ := s.ti.typeOfAST(l.X)
	if ptr, ok := typeUnder(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	st, ok := typeUnder(typ).(*types.Struct)
	for i := 0; ok && i < st.NumFields(); i++ {
		if types.Object(st.Field(i)) == s.ti.objectOf(l.Sel) {
			return true
		}
	}
	return false
}

func (s *sameFields) byValue(fl *ast.Field) { s.copies(s.ti.typeOfAST(fl.Type)) }

// copies notes that code copies a value of type typ.
func (s *sameFields) copies(typ types.Type) {
	switch typeUnder(typ).(type) {
	case nil:
		return
	case *types.Struct, *types.Array:
	case *types.Tuple:
		for i := 0; i < typ.(*types.Tuple).Len(); i++ {
			s.copies(typ.(*types.Tuple).At(i).Type())
		}
		return
	default:
		return
	}
	for _, was := range s.copied {
		if types.Identical(was, typ) {
			return
		}
	}
	s.copied = append(s.copied, typ)
}

// sameOwner: what field v leads to always has the owner of the struct it is in.
func (s *sameFields) sameOwner(v *types.Var) bool {
	if v == nil || !v.IsField() || v.Exported() || v.Embedded() || v.Pkg() == nil || s.ti.pkg == v.Pkg() || !isPointer(v.Type()) {
		return false
	}
	if was, ok := s.answer[v]; ok {
		return was
	}
	assume := map[any]bool{}
	ok := s.field(v, assume)
	s.answer[v] = ok
	return ok
}

// holdsField: a value of type typ holds the field v itself.
func holdsField(typ types.Type, v *types.Var) bool {
	switch u := typeUnder(typ).(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if u.Field(i) == v || holdsField(u.Field(i).Type(), v) {
				return true
			}
		}
	case *types.Array:
		return holdsField(u.Elem(), v)
	}
	return false
}

// field, own and result assume what they are already asked to show.
func (s *sameFields) field(v *types.Var, assume map[any]bool) bool {
	if assume[v] {
		return true
	}
	if v.Exported() || v.Embedded() || !isPointer(v.Type()) {
		return false
	}
	assume[v] = true
	for _, typ := range s.copied {
		if holdsField(typ, v) {
			return false
		}
	}
	for _, st := range s.fields[v] {
		if _, lit := st.of.(*ast.CompositeLit); !lit && !s.own(st.of, st.in, assume) || !s.part(st, assume) {
			return false
		}
	}
	return true
}

type resultOf struct {
	fn *types.Func
	i  int
}

func (s *sameFields) part(p part, assume map[any]bool) bool {
	return p.e != nil && (p.i >= 0 && s.result(p.e, p.i, p.in, assume) || p.i < 0 && s.own(p.e, p.in, assume))
}

// own: e is nil, new, or has the owner of in's receiver.
func (s *sameFields) own(e ast.Expr, in *types.Func, assume map[any]bool) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.UnaryExpr:
		_, lit := ast.Unparen(x.X).(*ast.CompositeLit)
		return x.Op == token.AND && lit
	case *ast.SelectorExpr:
		v, ok := s.ti.objectOf(x.Sel).(*types.Var)
		return ok && v.IsField() && s.plain(x) && s.own(x.X, in, assume) && s.field(v, assume)
	case *ast.CallExpr:
		return s.result(x, 0, in, assume)
	case *ast.Ident:
		o := s.ti.objectOf(x)
		if _, isNil := o.(*types.Nil); isNil {
			return true
		}
		v, ok := o.(*types.Var)
		if !ok || in == nil || !isPointer(v.Type()) || v.Pkg() == nil || v.Parent() == v.Pkg().Scope() || s.ti.codeIndexOf().addr[v] || s.params[v] {
			return false
		}
		if assume[v] {
			return true
		}
		sig := in.Type().(*types.Signature)
		for i := 0; i < sig.Params().Len(); i++ {
			if sig.Params().At(i) == v {
				return false
			}
		}
		recv := s.recvOf(in)
		known := v == recv
		if u := s.ti.codeIndexOf().decls[in]; u != nil && u.typ.Results != nil {
			for _, fl := range u.typ.Results.List {
				for _, id := range fl.Names {
					known = known || s.ti.objectOf(id) == o
				}
			}
		}
		if !known && len(s.vars[v]) == 0 && !s.declared(v, in) {
			return false
		}
		assume[v] = true
		for _, p := range s.vars[v] {
			if p.in != in || !s.part(p, assume) {
				return false
			}
		}
		return true
	}
	return false
}

// recvOf is fn's receiver variable, nil when it has none that is a pointer.
func (s *sameFields) recvOf(fn *types.Func) *types.Var {
	u := s.ti.codeIndexOf().decls[fn]
	if u == nil || u.recv == nil || len(u.recv.List) != 1 || len(u.recv.List[0].Names) != 1 {
		return nil
	}
	v, _ := s.ti.objectOf(u.recv.List[0].Names[0]).(*types.Var)
	return v
}

// declared: in's body declares v with "var v T", so it starts as nil.
func (s *sameFields) declared(v *types.Var, in *types.Func) (found bool) {
	u := s.ti.codeIndexOf().decls[in]
	if u == nil {
		return false
	}
	ast.Inspect(u.body, func(n ast.Node) bool {
		if vs, ok := n.(*ast.ValueSpec); ok {
			for _, id := range vs.Names {
				found = found || s.ti.objectOf(id) == types.Object(v)
			}
		}
		return !found
	})
	return found
}

// result is own for result i of the call e.
func (s *sameFields) result(e ast.Expr, i int, in *types.Func, assume map[any]bool) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	var fn *types.Func
	switch f := ast.Unparen(call.Fun).(type) {
	case *ast.Ident:
		if name := builtinObject(s.ti.objectOf(f)); name != "" {
			return name == "new"
		}
		fn, _ = s.ti.objectOf(f).(*types.Func)
	case *ast.SelectorExpr:
		fn, _ = s.ti.objectOf(f.Sel).(*types.Func)
		if fn != nil && fn.Type().(*types.Signature).Recv() != nil {
			if !types.Identical(s.ti.typeOfAST(f.X), fn.Type().(*types.Signature).Recv().Type()) || !s.own(f.X, in, assume) {
				return false // also a method an embedded field adds
			}
		}
	}
	u := s.ti.codeIndexOf().decls[fn]
	if fn == nil || u == nil {
		return false
	}
	key := resultOf{fn, i}
	if assume[key] {
		return true
	}
	assume[key] = true
	sig := fn.Type().(*types.Signature)
	if i >= sig.Results().Len() || !isPointer(sig.Results().At(i).Type()) {
		return false
	}
	for _, r := range s.rets[fn] {
		switch len(r.Results) {
		case sig.Results().Len():
			if !s.own(r.Results[i], fn, assume) {
				return false
			}
		case 1:
			if !s.result(r.Results[0], i, fn, assume) {
				return false
			}
		default: // a bare return
			if !s.named(u, i, fn, assume) {
				return false
			}
		}
	}
	return !defers(u.body) || s.named(u, i, fn, assume)
}

// named is own for fn's result variable i; true when it has no name.
func (s *sameFields) named(u *codeUnit, i int, fn *types.Func, assume map[any]bool) bool {
	n := 0
	for _, fl := range u.typ.Results.List {
		for _, id := range fl.Names {
			if n == i {
				return id.Name == "_" || s.own(id, fn, assume)
			}
			n++
		}
		if len(fl.Names) == 0 {
			n++
		}
	}
	return true
}

func defers(b *ast.BlockStmt) (found bool) {
	ast.Inspect(b, func(n ast.Node) bool {
		_, d := n.(*ast.DeferStmt)
		found = found || d
		return !found
	})
	return found
}
