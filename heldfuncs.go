package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// runsHeldFunc: the library function fn, or one it calls, calls a function
// value that is not simply one of its parameters, hands one on, or calls a
// method of an open interface. A function nobody found counts.
func (ti *typeIndex) runsHeldFunc(fn *types.Func) bool {
	return fn == nil || ti != nil && ti.heldRuns[fn.FullName()]
}

// noteHeldRuns adds the functions of one library package for which that holds
// to out. Its imports are already there.
func noteHeldRuns(gofs []*ast.File, info *types.Info, out map[string]bool) {
	calls := map[string][]string{}
	for _, f := range gofs {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fn, ok := info.Defs[fd.Name].(*types.Func)
			if !ok {
				continue
			}
			name, params, set := fn.FullName(), fn.Signature().Params(), setVars(fd.Body, info)
			calls[ownMethods(fn)] = append(calls[ownMethods(fn)], name)
			// param: e is a parameter that keeps what the caller gave it.
			param := func(e ast.Expr) bool {
				id, ok := ast.Unparen(e).(*ast.Ident)
				for i := range params.Len() {
					if ok && info.Uses[id] == params.At(i) {
						return !set[params.At(i)]
					}
				}
				return false
			}
			// held: e is a function value from somewhere else than a parameter.
			held := func(e ast.Expr) bool {
				if tv := info.Types[e]; tv.Type == nil || tv.IsType() || tv.IsNil() || param(e) {
					return false
				} else if _, isFunc := tv.Type.Underlying().(*types.Signature); !isFunc {
					return false
				}
				switch e := ast.Unparen(e).(type) {
				case *ast.FuncLit:
					return false
				case *ast.Ident:
					_, declared := info.Uses[e].(*types.Func)
					return !declared
				case *ast.SelectorExpr:
					f, declared := info.Uses[e.Sel].(*types.Func)
					return !declared || openMethod(f) && f.Exported()
				default:
					unlisted(e, 0) // held: no name says what it is
				}
				return true
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if info.Types[n.Fun].IsType() || info.Types[n.Fun].IsBuiltin() {
						return true
					}
					out[name] = out[name] || held(n.Fun) || slices.ContainsFunc(n.Args, held)
					switch fun := ast.Unparen(n.Fun).(type) {
					case *ast.Ident:
						if f, ok := info.Uses[fun].(*types.Func); ok {
							calls[name] = append(calls[name], f.FullName())
						}
					case *ast.SelectorExpr:
						if f, ok := info.Uses[fun.Sel].(*types.Func); ok {
							calls[name] = append(calls[name], f.FullName(), ownMethods(f))
						}
					default:
						unlisted(fun, 0) // held has counted it, and a literal's body is read here
					}
				default:
					unlisted(n, kRuns) // only a call runs code
				}
				return true
			})
		}
	}
	delete(calls, "")
	for changed := true; changed; {
		changed = false
		for name, to := range calls {
			for _, c := range to {
				if out[c] && !out[name] {
					out[name], changed = true, true
				}
			}
		}
	}
}

// ownMethods names all methods with the hidden name of f: a call through an
// interface runs one of them, never one of another package. "" for others.
func ownMethods(f *types.Func) string {
	if f.Exported() || f.Pkg() == nil || f.Signature().Recv() == nil {
		return ""
	}
	return f.Pkg().Path() + "." + f.Name()
}

// setVars is the variables body may change after their declaration, by name or
// through a pointer.
func setVars(body ast.Node, info *types.Info) map[types.Object]bool {
	out := map[types.Object]bool{}
	set := func(e ast.Expr) {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			out[info.Uses[id]] = true
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				set(l)
			}
		case *ast.RangeStmt:
			for _, l := range []ast.Expr{x.Key, x.Value} {
				if l != nil {
					set(l)
				}
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				set(x.X)
			}
		case *ast.SelectorExpr: // a method on a pointer takes the address
			if f, ok := info.Uses[x.Sel].(*types.Func); ok && f.Signature().Recv() != nil && isPointerType(f.Signature().Recv().Type()) {
				set(x.X)
			}
		case *ast.IncDecStmt:
			set(x.X)
		case *ast.CallExpr:
			// it changes a variable here only through its address
		default:
			unlisted(x, kWrites) // a new name is another variable
		}
		return true
	})
	return out
}

// openMethod: f is a method of an interface that a user can implement.
func openMethod(f *types.Func) bool {
	recv := f.Signature().Recv()
	return recv != nil && types.IsInterface(recv.Type()) && !isVMSealedInterface(recv.Type())
}

// assumeHoldsFunc: a parameter or the receiver holds, in a field or an
// element, a function or an open interface value the library may call. A bare
// function parameter has its own contract (ranCallbacks).
func assumeHoldsFunc(sc *specScope) bool {
	for name, typ := range sc.names {
		if typ == nil || name == "result" {
			continue
		}
		if _, bare := typ.Underlying().(*types.Signature); !bare && holdsCode(typ, map[types.Type]bool{}) {
			return true
		}
	}
	return false
}

func holdsCode(typ types.Type, seen map[types.Type]bool) bool {
	if seen[typ] {
		return false
	}
	seen[typ] = true
	switch u := typ.Underlying().(type) {
	case *types.Signature:
		return true
	case *types.Interface:
		for m := range u.Methods() {
			if m.Exported() {
				return !isVMSealedInterface(typ)
			}
		}
		return false // others can embed one, but not replace a hidden method
	case *types.Map:
		return holdsCode(u.Key(), seen) || holdsCode(u.Elem(), seen)
	case interface{ Elem() types.Type }: // pointer, slice, array, channel
		return holdsCode(u.Elem(), seen)
	case *types.Struct:
		for i := range u.NumFields() {
			if holdsCode(u.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}
