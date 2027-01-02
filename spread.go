package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
)

// f(g()), where g gives several values, has one argument to look at and
// several to judge. No check meets it: the plain layer splits it in the files
// that are translated (plain.spread), spreadArgs in those that are only read.

// spreads is what g gives when x is f(g()) and g gives several values, else nil.
func spreads(x *ast.CallExpr, info *types.Info) *types.Tuple {
	if len(x.Args) != 1 {
		return nil
	}
	tup, ok := info.TypeOf(x.Args[0]).(*types.Tuple)
	if !ok || tup.Len() < 2 {
		return nil
	}
	return tup
}

// spreadArgs gives every call in files one argument for each value:
//
//	f(g())         =>   func() R { p0, p1 := g(); return f(p0, p1) }()
//	defer f(g())   =>   { p0, p1 := g(); defer f(p0, p1) }
func spreadArgs(files []*ast.File, info *types.Info, pkg *types.Package) {
	// split names what x's argument gives and passes the names in its place.
	split := func(x *ast.CallExpr, tup *types.Tuple) ast.Stmt {
		as := &ast.AssignStmt{Tok: token.DEFINE, TokPos: x.Lparen, Rhs: x.Args}
		val := info.Types[x.Args[0]]
		x.Args = nil
		for i := range tup.Len() {
			v := types.NewVar(x.Lparen, pkg, "p"+strconv.Itoa(i), tup.At(i).Type())
			def, use := &ast.Ident{Name: v.Name(), NamePos: x.Lparen}, &ast.Ident{Name: v.Name(), NamePos: x.Lparen}
			info.Defs[def], info.Uses[use] = v, v
			val.Type = v.Type()
			info.Types[use] = val
			as.Lhs, x.Args = append(as.Lhs, def), append(x.Args, use)
		}
		return as
	}
	later := func(s ast.Stmt) ast.Stmt {
		d, ok := s.(*ast.DeferStmt)
		if !ok {
			return s
		}
		if tup := spreads(d.Call, info); tup != nil {
			return &ast.BlockStmt{Lbrace: d.Defer, List: []ast.Stmt{split(d.Call, tup), d}, Rbrace: d.End()}
		}
		return s
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BlockStmt:
				for i, s := range x.List {
					x.List[i] = later(s)
				}
			case *ast.CaseClause:
				for i, s := range x.Body {
					x.Body[i] = later(s)
				}
			case *ast.LabeledStmt:
				x.Stmt = later(x.Stmt)
			case *ast.CallExpr:
				tup := spreads(x, info)
				if tup == nil {
					return true
				}
				call := *x
				body := []ast.Stmt{split(&call, tup)}
				ft, sig := &ast.FuncType{Func: x.Lparen, Params: &ast.FieldList{}}, (*types.Tuple)(nil)
				tv := info.Types[x]
				info.Types[&call] = tv
				if tv.IsVoid() {
					body = append(body, &ast.ExprStmt{X: &call})
				} else {
					body = append(body, &ast.ReturnStmt{Return: x.Lparen, Results: []ast.Expr{&call}})
					if sig, _ = tv.Type.(*types.Tuple); sig == nil {
						sig = types.NewTuple(types.NewParam(x.Lparen, pkg, "", tv.Type))
					}
					ft.Results = &ast.FieldList{}
					for i := range sig.Len() {
						typ, is := &ast.Ident{Name: "_", NamePos: x.Lparen}, typeValue
						is.Type = sig.At(i).Type()
						info.Types[typ] = is
						ft.Results.List = append(ft.Results.List, &ast.Field{Type: typ})
					}
				}
				lit := &ast.FuncLit{Type: ft, Body: &ast.BlockStmt{Lbrace: x.Lparen, List: body, Rbrace: x.Rparen}}
				fun := info.Types[call.Args[0]]
				fun.Type = types.NewSignatureType(nil, nil, nil, nil, sig, false)
				info.Types[lit] = fun
				x.Fun, x.Args = lit, nil
			default:
				unlisted(n, kRuns) // no other kind holds a list of statements, or is a call
			}
			return true
		})
	}
}
