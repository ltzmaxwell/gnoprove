package main

import (
	"go/ast"
	"testing"
)

func TestFoldAndFlip(t *testing.T) {
	env := map[string]ast.Expr{
		"amount":         gnoLit(planValue{Kind: "int", Type: "int64"}, "5"),
		"gnoproveCaller": gnoLit(planValue{Kind: "string", Type: "address"}, "g1x"),
	}
	var reads []string
	e := subst(mustParse("BalanceOf(gnoproveCaller) == gnoproveOld0-amount"), env, func(c *ast.CallExpr) ast.Expr {
		reads = append(reads, gnoText(c))
		return nil
	}, "wugnot")
	if len(reads) != 1 || reads[0] != `wugnot.BalanceOf(address("g1x"))` {
		t.Fatalf("getter read as %q", reads)
	}
	e = subst(e, map[string]ast.Expr{"gnoproveOld0": goLit("int", "12")}, nil, "")
	e = subst(e, nil, func(*ast.CallExpr) ast.Expr { return goLit("int", "7") }, "")
	for _, want := range []bool{true, false} {
		got, err := evalBool(goForm(e))
		if err != nil || got != want {
			t.Fatalf("%s = %v, %v; want %v", gnoText(e), got, err, want)
		}
		if !flipFirst(e) {
			t.Fatal("no comparison flipped")
		}
	}
	if _, err := evalBool(goForm(mustParse(`int64(9223372036854775807) + 1 > 0`))); err == nil {
		t.Fatal("int64 overflow folded silently")
	}
}
