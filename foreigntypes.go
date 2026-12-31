package main

import (
	"go/types"
	"slices"
)

// foreignTypes: what types an object of another realm may have in this package.
// It follows no value: a name of another realm's, or of a library's variable,
// lets in all that its type leads to. A library call that may write such an
// object gets the owner check even where the flow says none can be there.
type foreignTypes struct {
	p     *pointsTo
	every bool // an `any` came from outside
	list  []types.Type
	seen  map[string]bool
	cache map[types.Type]bool
}

func (t *translator) foreignTypesOf(p *pointsTo) *foreignTypes {
	f := &foreignTypes{p: p, seen: map[string]bool{}, cache: map[types.Type]bool{}}
	if t.ti.goInfo == nil {
		return f
	}
	other := func(o types.Object) bool { return o.Pkg() != nil && !p.own(o.Pkg()) }
	for _, o := range t.ti.goInfo.Uses {
		switch o := o.(type) {
		case *types.Var:
			if other(o) && (isRealmPath(o.Pkg().Path()) || !o.IsField() && o.Parent() == o.Pkg().Scope()) {
				f.reach(o.Type())
			}
		case *types.Func:
			if other(o) && isRealmPath(o.Pkg().Path()) {
				f.reach(o.Type())
			}
		case *types.TypeName:
			if other(o) && isRealmPath(o.Pkg().Path()) {
				f.reach(o.Type())
				f.reach(types.NewPointer(o.Type()))
			}
		}
	}
	return f
}

// given reaches what another realm may hand back to code in a value of typ that
// this package gave it: a function's parameters, and those of the methods it
// may call through an interface on one of this package's types.
func (f *foreignTypes) given(typ types.Type) {
	if typ == nil || f.seen["given "+typeKey(typ)] || isRealmValueType(typ) {
		return
	}
	f.seen["given "+typeKey(typ)] = true
	called := func(sig *types.Signature) {
		for i := range sig.Params().Len() {
			f.reach(sig.Params().At(i).Type())
		}
		for i := range sig.Results().Len() {
			f.given(sig.Results().At(i).Type())
		}
	}
	switch u := typ.Underlying().(type) {
	case *types.Signature:
		called(u)
	case *types.Pointer:
		f.given(u.Elem())
	case *types.Slice:
		f.given(u.Elem())
	case *types.Array:
		f.given(u.Elem())
	case *types.Map:
		f.given(u.Key())
		f.given(u.Elem())
	case *types.Struct:
		for i := range u.NumFields() {
			f.given(u.Field(i).Type())
		}
	case *types.Interface:
		for _, n := range f.p.named {
			ptr := types.NewPointer(n)
			if types.IsInterface(n) || !f.p.own(n.Obj().Pkg()) || !types.Implements(ptr, u) {
				continue
			}
			ms := types.NewMethodSet(ptr)
			for i := range ms.Len() {
				if fn, ok := ms.At(i).Obj().(*types.Func); ok && fn.Exported() {
					called(fn.Type().(*types.Signature))
				}
			}
		}
	}
}

func (f *foreignTypes) reach(typ types.Type) {
	if typ == nil || f.seen[typeKey(typ)] || isRealmValueType(typ) {
		return
	}
	f.seen[typeKey(typ)] = true
	if n, ok := types.Unalias(typ).(*types.Named); ok {
		if n.Obj().Pkg() != nil && f.p.own(n.Obj().Pkg()) {
			return // only this realm makes objects of its own types
		}
		ms := types.NewMethodSet(types.NewPointer(n))
		for i := range ms.Len() {
			if fn, ok := ms.At(i).Obj().(*types.Func); ok && fn.Exported() {
				f.reach(fn.Type())
			}
		}
	}
	switch u := typ.Underlying().(type) {
	case *types.Pointer:
		if n, ok := types.Unalias(u.Elem()).(*types.Named); ok && n.Obj().Pkg() != nil && f.p.own(n.Obj().Pkg()) {
			return
		}
		f.list = append(f.list, typ)
		f.reach(u.Elem())
	case *types.Slice:
		f.list = append(f.list, typ)
		f.reach(u.Elem())
	case *types.Array:
		f.reach(u.Elem())
	case *types.Map:
		f.list = append(f.list, typ)
		f.reach(u.Key())
		f.reach(u.Elem())
	case *types.Struct:
		for i := range u.NumFields() {
			f.reach(u.Field(i).Type())
		}
	case *types.Signature:
		f.list = append(f.list, typ)
		for i := range u.Results().Len() {
			f.reach(u.Results().At(i).Type())
		}
		for i := range u.Params().Len() {
			f.given(u.Params().At(i).Type())
		}
	case *types.Interface:
		if u.NumMethods() == 0 {
			f.every = true
			return
		}
		for i := range u.NumMethods() {
			f.reach(u.Method(i).Type())
		}
		for _, n := range f.p.named {
			if !types.IsInterface(n) && types.Implements(types.NewPointer(n), u) {
				f.reach(types.NewPointer(n))
			}
		}
	}
}

// may: a place of type typ may hold another realm's object.
func (f *foreignTypes) may(typ types.Type) bool {
	if f == nil || typ == nil || !f.every && len(f.list) == 0 || isRealmValueType(typ) {
		return false
	}
	yes, ok := f.cache[typ]
	if ok {
		return yes
	}
	switch u := typ.Underlying().(type) {
	case *types.Pointer:
		n, named := types.Unalias(u.Elem()).(*types.Named)
		if !named || n.Obj().Pkg() == nil || !f.p.own(n.Obj().Pkg()) {
			yes = f.every || slices.ContainsFunc(f.list, func(e types.Type) bool {
				ptr, ok := e.Underlying().(*types.Pointer)
				return ok && types.IdenticalIgnoreTags(ptr.Elem().Underlying(), u.Elem().Underlying())
			})
		}
	case *types.Slice, *types.Map, *types.Signature:
		yes = f.every || slices.ContainsFunc(f.list, func(e types.Type) bool { return types.IdenticalIgnoreTags(e.Underlying(), u) })
	case *types.Interface:
		yes = f.every || slices.ContainsFunc(f.list, func(e types.Type) bool { return types.Implements(e, u) })
	}
	f.cache[typ] = yes
	return yes
}
