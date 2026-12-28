package main

import (
	"go/ast"
	"go/types"
	"strings"
)

// A library that holds an object in a hidden field and never hands it out, or
// takes one in, writes no object of its caller: grc20's ledger and its tree of
// balances. handedOut finds, for one package, the types it does hand around.

// handedOut lists the types of other packages (spotType) that pkg's code lets
// in or out: in a signature, a visible field or variable, an interface, an
// argument, a method taken as a value, or from another package's variable.
func handedOut(gofs []*ast.File, info *types.Info, pkg *types.Package) map[string]bool {
	out := map[string]bool{}
	note := func(t types.Type) {
		if t != nil {
			mentions(t, pkg, out, 0)
		}
	}
	for _, f := range gofs {
		called := map[ast.Expr]bool{}
		eachConversion(f, info, func(_, from types.Type, _ ast.Node) { note(from) })
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncType:
				for _, l := range []*ast.FieldList{x.Params, x.Results} {
					if l != nil {
						for _, p := range l.List {
							note(info.TypeOf(p.Type))
						}
					}
				}
			case *ast.StructType:
				for _, p := range x.Fields.List {
					if len(p.Names) == 0 || p.Names[0].IsExported() || p.Names[len(p.Names)-1].IsExported() {
						note(info.TypeOf(p.Type))
					}
				}
			case *ast.TypeAssertExpr:
				if x.Type != nil {
					note(info.TypeOf(x.Type))
				}
			case *ast.CaseClause:
				for _, e := range x.List {
					if info.Types[e].IsType() {
						note(info.TypeOf(e))
					}
				}
			case *ast.CallExpr:
				called[ast.Unparen(x.Fun)] = true
				for _, a := range x.Args {
					note(info.TypeOf(a))
				}
				if fn := staticCallee(info, x); fn != nil && fn.Pkg() != pkg {
					got := map[string]bool{}
					mentions(fn.Signature().Results(), pkg, got, 0)
					for t := range got { // avl.NewTree makes a new one
						if fn.Pkg() == nil || !strings.HasPrefix(t, fn.Pkg().Path()+".") {
							out[t] = true
						}
					}
				}
			case *ast.SelectorExpr:
				if sel := info.Selections[x]; sel != nil && sel.Kind() != types.FieldVal && !called[x] {
					note(sel.Recv())
				}
			case *ast.Ident:
				v, ok := info.ObjectOf(x).(*types.Var)
				if ok && (v.Pkg() != pkg || packageVar(v) && v.Exported()) {
					note(v.Type())
				}
			}
			return true
		})
	}
	return out
}

// mentions adds to out the named types of other packages that t is built from.
func mentions(t types.Type, pkg *types.Package, out map[string]bool, depth int) {
	if depth > 8 {
		return
	}
	switch u := types.Unalias(t).(type) {
	case *types.Named:
		if u.Obj().Pkg() != pkg {
			out[spotType(u)] = true
		} else if _, st := u.Underlying().(*types.Struct); !st {
			mentions(u.Underlying(), pkg, out, depth+1)
		}
	case *types.Struct:
		for i := range u.NumFields() {
			mentions(u.Field(i).Type(), pkg, out, depth+1)
		}
	case *types.Map:
		mentions(u.Key(), pkg, out, depth+1)
		mentions(u.Elem(), pkg, out, depth+1)
	case *types.Signature:
		mentions(u.Params(), pkg, out, depth+1)
		mentions(u.Results(), pkg, out, depth+1)
	case *types.Tuple:
		for i := range u.Len() {
			mentions(u.At(i).Type(), pkg, out, depth+1)
		}
	case interface{ Elem() types.Type }:
		mentions(u.Elem(), pkg, out, depth+1)
	}
}

// mayReach: a value of type t given to a library may lead it to an owner that
// the caller has too. A hidden field of a package that keeps its owners to
// itself is not such a way.
func (s *swallows) mayReach(t types.Type, owner string, own *types.Package) bool {
	seen := map[string]bool{}
	var walk func(types.Type) bool
	walk = func(t types.Type) bool {
		k := spotType(t)
		if k == owner {
			return true
		}
		if seen[k] {
			return false
		}
		seen[k] = true
		switch u := t.Underlying().(type) {
		case *types.Struct:
			for i := range u.NumFields() {
				f := u.Field(i)
				if f.Pkg() != nil && f.Pkg() != own && !f.Exported() && !f.Embedded() {
					if out, known := s.handedOut[f.Pkg().Path()]; known && !out[owner] {
						got := map[string]bool{}
						if mentions(f.Type(), f.Pkg(), got, 0); got[owner] {
							continue
						}
					}
				}
				if walk(f.Type()) {
					return true
				}
			}
		case *types.Map:
			return walk(u.Key()) || walk(u.Elem())
		case interface{ Elem() types.Type }:
			return walk(u.Elem())
		}
		return false
	}
	return walk(t)
}
