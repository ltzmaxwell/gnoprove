package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
)

// The VM's print and println run String, or else Error, of every value that has
// one. Library code gets these calls written out before anything reads it, so
// each scan meets them as calls; this package's own scans ask printCalls.

// typeValue is what go/types records for a type expression; its fields for that
// are hidden, so it is taken from a real one.
var typeValue, _ = types.Eval(token.NewFileSet(), nil, token.NoPos, "error")

// textMethod is the interface method name: func() string.
var textMethod = func() map[string]*types.Func {
	out := map[string]*types.Func{}
	for _, name := range []string{"String", "Error"} {
		str := types.NewTuple(types.NewVar(token.NoPos, nil, "", types.Typ[types.String]))
		fn := types.NewFunc(token.NoPos, nil, name, types.NewSignatureType(nil, nil, nil, nil, str, false))
		out[name] = types.NewInterfaceType([]*types.Func{fn}, nil).Complete().Method(0)
	}
	return out
}()

// textMethodOf is typ's own method name, when print would run it.
func textMethodOf(typ types.Type, name string) *types.Selection {
	sel := types.NewMethodSet(typ).Lookup(nil, name)
	if sel == nil || !types.Identical(sel.Type(), textMethod[name].Type()) {
		return nil
	}
	return sel
}

// printCalls are the calls print makes on e, a value of type typ. They have no
// position, so no lookup by place meets them.
func printCalls(info *types.Info, e ast.Expr, typ types.Type) (out []ast.Expr) {
	if tup, ok := typ.(*types.Tuple); ok && tup.Len() == 1 {
		typ = tup.At(0).Type()
	}
	if typ == nil {
		typ = types.Universe.Lookup("any").Type()
	}
	if !typeMayDispatchPrint(typ) {
		return nil
	}
	val := info.Types[e]
	val.Value = nil
	put := func(e ast.Expr, typ types.Type) ast.Expr {
		tv := val
		tv.Type = typ
		info.Types[e] = tv
		return e
	}
	for _, name := range []string{"String", "Error"} {
		on, sel := put(&ast.ParenExpr{X: e}, typ), textMethodOf(typ, name)
		if sel == nil && types.IsInterface(typ) { // what it holds may have one
			it := textMethod[name].Signature().Recv().Type()
			as := &ast.InterfaceType{Methods: &ast.FieldList{}}
			tv := typeValue
			tv.Type = it
			info.Types[as] = tv
			on, sel = put(&ast.ParenExpr{X: put(&ast.TypeAssertExpr{X: on, Type: as}, it)}, it), textMethodOf(it, name)
		}
		if sel == nil {
			continue
		}
		fun := &ast.SelectorExpr{X: on, Sel: ast.NewIdent(name)}
		info.Uses[fun.Sel], info.Selections[fun] = sel.Obj(), sel
		put(fun, sel.Type())
		out = append(out, put(&ast.CallExpr{Fun: fun}, types.Typ[types.String]))
		if !types.IsInterface(typ) {
			break // String comes first
		}
	}
	return out
}

// writePrints writes the calls out in files: println(e) becomes
// println(e.Error()). Values that come later, or many from one call, go through
// a function literal: defer func(p0 T) { println(p0.Error()) }(e).
func writePrints(files []*ast.File, info *types.Info, pkg *types.Package) {
	print := func(call *ast.CallExpr, later bool) {
		if b := callsBuiltin(info, call); b != "print" && b != "println" {
			return
		}
		args := func(es []ast.Expr, typs []types.Type) (out []ast.Expr, found bool) {
			for i, e := range es {
				if ms := printCalls(info, e, typs[i]); len(ms) > 0 {
					out, found = append(out, ms...), true
				} else {
					out = append(out, e)
				}
			}
			return out, found
		}
		var typs []types.Type
		for _, a := range call.Args {
			if tup, ok := info.TypeOf(a).(*types.Tuple); ok {
				later = later || tup.Len() > 1
				for i := range tup.Len() {
					typs = append(typs, tup.At(i).Type())
				}
			} else {
				typs = append(typs, info.TypeOf(a))
			}
		}
		if !later {
			call.Args, _ = args(call.Args, typs)
			return
		}
		ft, vars, ps := &ast.FuncType{Params: &ast.FieldList{}}, []*types.Var{}, []ast.Expr{}
		for i, typ := range typs {
			if typ == nil || isUntypedNil(typ) {
				typ = types.Universe.Lookup("any").Type()
			}
			typs[i] = types.Default(typ)
			v := types.NewParam(token.NoPos, pkg, "p"+strconv.Itoa(i), typs[i])
			def, use := ast.NewIdent(v.Name()), ast.NewIdent(v.Name())
			info.Defs[def], info.Uses[use] = v, v
			tv := info.Types[call.Args[0]]
			tv.Type, tv.Value = typs[i], nil
			info.Types[use] = tv
			as := ast.NewIdent("_")
			tt := typeValue
			tt.Type = typs[i]
			info.Types[as] = tt
			ft.Params.List = append(ft.Params.List, &ast.Field{Names: []*ast.Ident{def}, Type: as})
			vars, ps = append(vars, v), append(ps, use)
		}
		ps, found := args(ps, typs)
		if !found {
			return
		}
		lit := &ast.FuncLit{Type: ft, Body: &ast.BlockStmt{List: []ast.Stmt{&ast.ExprStmt{X: &ast.CallExpr{Fun: call.Fun, Args: ps}}}}}
		tv := info.Types[call.Args[0]]
		tv.Type, tv.Value = types.NewSignatureType(nil, nil, nil, types.NewTuple(vars...), nil, false), nil
		info.Types[lit] = tv
		call.Fun = lit
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.DeferStmt:
				print(x.Call, true)
			case *ast.CallExpr:
				print(x, false)
			}
			return true
		})
	}
}

// printed is printCalls for a call in this package's own code; a library's are
// written out already.
func (ti *typeIndex) printed(x *ast.CallExpr) (out []*ast.CallExpr) {
	if ti.goInfo == nil || ti.goInfo.Types[x.Fun].Type == nil {
		return nil
	}
	ix := ti.codeIndexOf()
	if out, ok := ix.prints[x]; ok {
		return out
	}
	for _, a := range x.Args {
		typs := []types.Type{ti.goInfo.TypeOf(a)}
		if tup, ok := typs[0].(*types.Tuple); ok {
			typs = nil
			for i := range tup.Len() {
				typs = append(typs, tup.At(i).Type())
			}
		}
		for _, typ := range typs {
			for _, c := range printCalls(ti.goInfo, a, typ) {
				out = append(out, c.(*ast.CallExpr))
			}
		}
	}
	if ix.prints == nil {
		ix.prints = map[*ast.CallExpr][]*ast.CallExpr{}
	}
	ix.prints[x] = out
	return out
}
