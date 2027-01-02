package main

import (
	"go/ast"
	"go/types"
	"slices"
)

// madeElsewhere: typ is a struct type with no name, and another package may
// have made a value of it. The VM counts such a value as the realm's that wrote
// its type down, however often it is copied: `u := oth.U; u.N = 5` stops.
func (ti *typeIndex) madeElsewhere(typ types.Type) bool {
	if !unnamedStruct(typ) || ti.goInfo == nil {
		return false
	}
	if !ti.fromOutsideSet {
		ti.fromOutsideSet = true
		ti.fromOutside = ti.unnamedFromOutside()
	}
	return slices.ContainsFunc(ti.fromOutside, func(o types.Type) bool { return types.IdenticalIgnoreTags(o, typ) })
}

func unnamedStruct(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := types.Unalias(typ).(*types.Struct)
	return ok
}

// unnamedFromOutside are the unnamed struct types in what this package gets
// from others: their names, parameters, results of calls that are not its own
// functions', and what an interface is found to hold.
func (ti *typeIndex) unnamedFromOutside() []types.Type {
	var out []types.Type
	own := func(o types.Object) bool { return o.Pkg() == nil || o.Pkg() == ti.pkg }
	note := func(typ types.Type) {
		if typ == nil {
			return
		}
		typeReaches(typ, nil, func(h types.Type) bool {
			if unnamedStruct(h) {
				out = append(out, h)
			}
			return false
		})
	}
	for _, o := range ti.goInfo.Uses {
		if v, ok := o.(*types.Var); ok && !own(v) && isRealmPath(v.Pkg().Path()) {
			note(v.Type())
		}
	}
	for _, f := range ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncType:
				for _, p := range x.Params.List {
					note(ti.goInfo.TypeOf(p.Type))
				}
			case *ast.TypeAssertExpr:
				if x.Type != nil {
					note(ti.goInfo.TypeOf(x.Type))
				}
			case *ast.TypeSwitchStmt:
				for _, c := range x.Body.List {
					for _, e := range c.(*ast.CaseClause).List {
						note(ti.goInfo.TypeOf(e))
					}
				}
			case *ast.CallExpr:
				if tv := ti.goInfo.Types[x.Fun]; tv.IsType() || tv.IsBuiltin() {
					return true
				}
				if fn := staticCallee(ti.goInfo, x); fn == nil || !own(fn) {
					note(ti.goInfo.TypeOf(x))
				}
			default:
				unlisted(n, kRuns) // only a call brings a value from other code
			}
			return true
		})
	}
	return out
}
