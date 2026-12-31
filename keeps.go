package main

import "go/types"

// A library that holds an object in a hidden field and never hands it out, or
// takes one in, writes no object of its caller: grc20's ledger and its tree of
// balances. passedAcross finds, for one package, the types it does hand around.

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
// itself is not such a way. A function or a value of unknown type is one where
// the caller lets owners cross at all.
func (s *swallows) mayReach(t types.Type, owner string, own *types.Package, crosses bool) bool {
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
		case *types.Signature, *types.Interface:
			return crosses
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
