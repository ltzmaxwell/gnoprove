package main

import "github.com/gnolang/gno/gnovm/pkg/gnolang"

func nameExpr(n string) *gnolang.NameExpr {
	return &gnolang.NameExpr{Name: gnolang.Name(n)}
}

func selExpr(x gnolang.Expr, sel string) *gnolang.SelectorExpr {
	return &gnolang.SelectorExpr{X: x, Sel: gnolang.Name(sel)}
}
