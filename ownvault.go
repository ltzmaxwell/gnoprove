package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"path/filepath"
	"slices"
	"strconv"
)

// Any transaction may move the bank, so an invariant may say only what others
// cannot undo: that this realm's own address holds at least so much ugnot.
// Anyone may send there; only a banker made with this realm's own `cur` takes.

// vaultFloor: conj bounds ugnot(v) from below by something that does not read
// the bank, for a v that is this realm's own address. why says what else is
// missing when that is its shape.
func (t *translator) vaultFloor(conj string, readsBank func(string) bool) (ok bool, why string) {
	e, err := goTree(conj) // as one comparison: `ugnot(v) >= 1 ==> p` is none (FP-198)
	if err != nil {
		return false, ""
	}
	cmp, _ := ast.Unparen(e).(*ast.BinaryExpr)
	if cmp == nil {
		return false, ""
	}
	low, high := cmp.X, cmp.Y
	if cmp.Op == token.GEQ || cmp.Op == token.GTR {
		low, high = high, low
	} else if cmp.Op != token.LEQ && cmp.Op != token.LSS {
		return false, ""
	}
	call, _ := ast.Unparen(high).(*ast.CallExpr)
	if call == nil || len(call.Args) != 1 || readsBank(types.ExprString(low)) {
		return false, ""
	}
	fn, _ := call.Fun.(*ast.Ident)
	v, _ := ast.Unparen(call.Args[0]).(*ast.Ident)
	if fn == nil || fn.Name != "ugnot" || v == nil || !t.ownAddress(v.Name) {
		return false, ""
	}
	why = t.vaultHandedOut()
	return why == "", why
}

// ownAddress: the package variable name is only ever given cur.Address(), cur
// being the realm parameter of one of this package's crossing functions.
func (t *translator) ownAddress(name string) bool {
	o, ok := t.ti.pkg.Scope().Lookup(name).(*types.Var)
	ix := t.ti.codeIndexOf()
	if !ok || o.Exported() || ix.addr[o] {
		return false
	}
	return !slices.ContainsFunc(ix.given[o], func(e ast.Expr) bool {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Address" {
			return true
		}
		id, ok := ast.Unparen(sel.X).(*ast.Ident)
		return !ok || !t.crossingRealm(t.ti.objectOf(id))
	})
}

// crossingRealm: o is the first parameter, of type realm, of a function here,
// and never assigned.
func (t *translator) crossingRealm(o types.Object) bool {
	ix := t.ti.codeIndexOf()
	return o != nil && isRealmValueType(o.Type()) && len(ix.given[o]) == 1 && !ix.addr[o] &&
		slices.ContainsFunc(ix.own, func(u *codeUnit) bool {
			fd, ok := u.node.(*ast.FuncDecl)
			ps := paramObjs(t.ti, u.typ.Params)
			return ok && fd.Body != nil && len(ps) > 0 && ps[0] == o
		})
}

// vaultHandedOut says how code outside this run may spend this realm's coins,
// or "": a file not checked here makes a banker, or a banker or the realm
// value that makes one goes somewhere else.
func (t *translator) vaultHandedOut() string {
	ti := t.ti
	isBanker := func(typ types.Type) bool {
		n, ok := types.Unalias(nonNilRaw(typ)).(*types.Named)
		return ok && n.Obj().Name() == "Banker" && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "chain/banker"
	}
	// keeps: a local variable or parameter in which it is still seen as one. A
	// result, or a place of another type (any), loses sight of it.
	results := map[types.Object]bool{}
	for _, f := range ti.goFiles {
		ast.Inspect(f, func(n ast.Node) bool {
			if ft, ok := n.(*ast.FuncType); ok && ft.Results != nil {
				for _, r := range ft.Results.List {
					for _, id := range r.Names {
						results[ti.objectOf(id)] = true
					}
				}
			}
			return true
		})
	}
	why := ""
	for _, f := range ti.goFiles {
		file := filepath.Base(ti.goFset.Position(f.Pos()).Filename)
		if file == ".gnobuiltins.gno" {
			continue
		}
		var up []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				up = up[:len(up)-1]
				return true
			}
			up = append(up, n)
			e, ok := n.(ast.Expr)
			if _, paren := e.(*ast.ParenExpr); !ok || paren || why != "" || len(up) < 2 || ti.isTypeAST(e) {
				return true
			}
			typ := ti.typeOfAST(e)
			if id, isID := e.(*ast.Ident); isID && typ == nil {
				if o := ti.objectOf(id); o != nil {
					typ = o.Type()
				}
			}
			if typ == nil {
				return true
			}
			money := isBanker(typ)
			if _, isID := e.(*ast.Ident); !money && !(isID && isRealmValueType(typ)) {
				return true
			}
			if money && !t.checkedHere[file] {
				why = file + " uses a banker and is not checked in this run"
				return true
			}
			at := len(up) - 2
			for ; at > 0; at-- { // out of its brackets
				paren, ok := up[at].(*ast.ParenExpr)
				if !ok {
					break
				}
				e = paren
			}
			switch p := up[at].(type) {
			case *ast.Field:
				return true
			case *ast.SelectorExpr:
				if _, method := ti.objectOf(p.Sel).(*types.Func); !money || !method {
					return true // the name of what is judged one step out
				}
				out := at - 1
				for ; out > 0; out-- {
					if _, paren := up[out].(*ast.ParenExpr); !paren {
						break
					}
				}
				if call, ok := up[out].(*ast.CallExpr); ok && ast.Unparen(call.Fun) == p {
					return true // its method, called at once
				}
			case *ast.AssignStmt:
				if id, ok := p.Lhs[0].(*ast.Ident); ok && money && len(p.Lhs) == 1 {
					if v, ok := ti.objectOf(id).(*types.Var); ok && v.Parent() != ti.pkg.Scope() && isBanker(v.Type()) && !results[v] {
						return true
					}
				}
			case *ast.CallExpr:
				if p.Fun == e {
					return true
				}
				if id, ok := ast.Unparen(p.Fun).(*ast.Ident); ok {
					if ti.builtinAST(id) == "cross" {
						return true
					}
					if fn, own := ti.objectOf(id).(*types.Func); own && fn.Pkg() == ti.pkg {
						at := paramAt(fn.Type().(*types.Signature), slices.Index(p.Args, e), p.Ellipsis.IsValid())
						if at != nil && (money && isBanker(at) || !money && isRealmValueType(at)) {
							return true
						}
					}
				}
				if sel, ok := ast.Unparen(p.Fun).(*ast.SelectorExpr); ok && !money {
					if fn, ok := ti.objectOf(sel.Sel).(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "chain/banker" {
						return true
					}
				}
			case *ast.ExprStmt:
				return true
			default:
				unlisted(p, 0) // it is handed on or kept
			}
			what := "this realm's value, which makes one,"
			if money {
				what = "a banker"
			}
			why = what + " is handed on or kept at " + file + ":" + strconv.Itoa(ti.goFset.Position(e.Pos()).Line)
			return true
		})
	}
	return why
}
