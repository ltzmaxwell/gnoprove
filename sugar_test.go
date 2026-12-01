package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// sugarRoot points GNOROOT at the checkout holding this tool, so a temp
// package can import avl.
func sugarRoot(t *testing.T) {
	if here, err := filepath.Abs("sugar_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
}

// TestSugarTwins: sugar.gno is sugar_old.gno with every clause in the
// readable forms, so the two must emit the same Viper, byte for byte.
func TestSugarTwins_T223(t *testing.T) {
	old, trOld, err := translatePackage([]string{"testdata/sugar_old.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{"testdata/sugar.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if r := append(trOld.refusals(), tr.refusals()...); len(r) > 0 {
		t.Fatalf("refused: %v", r)
	}
	if want := strings.ReplaceAll(old, "sugar_old", "sugar"); got != want {
		t.Errorf("the twins differ:\n%s", firstDiff(want, got))
	}
}

// TestSugarTwins: what is true under the opaque-call forget (T228); the old
// property waits in TestSugarTwins_T223.
func TestSugarTwins(t *testing.T) {
	_, tr, err := translatePackage([]string{"testdata/sugar.gno"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.errs) != 0 {
		t.Errorf("refused: %v", tr.errs)
	}
}

// TestSugarRows: each form against the clause it stands for, one function
// apiece, beyond what the twins cover (key forms, MinInt64, shares).
func TestSugarRows(t *testing.T) {
	sugarRoot(t)
	head := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/objects\" O\n\ntype O struct{ id string; n int }\n\nvar objs avl.Tree\n\n"
	rows := []struct{ sugar, old, sig string }{
		{`for each k, o in objs: o.id == k`, `forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).id == k`, "f()"},
		{`for each key k in objs: k < "b"`, `forall k string :: {has(objs, k)} has(objs, k) ==> k < "b"`, "f()"},
		{`for each o in objs where o.n > 0 || o.n < -1: o.id != ""`, `forall k string :: {obj(objs, k)} has(objs, k) && (obj(objs, k).n > 0 || obj(objs, k).n < -1) ==> obj(objs, k).id != ""`, "f()"},
		{`for each o in objs: o.n >= 0`, `forall k_obj string :: {obj(objs, k_obj)} has(objs, k_obj) ==> obj(objs, k_obj).n >= 0`, "f(k int)"},
		{`x >= MinInt64 && x-MinInt64 >= 0`, `x >= -9223372036854775808 && x- -9223372036854775808 >= 0`, "f(x int)"},
		{`!unchanged(x, y)`, `!(x == old(x) && y == old(y))`, "f(x, y int)"},
		{`reads(p, 1/4) && owns(q) && ownsAll(s)`, `acc(p, 1/4) && acc(q) && accAll(s)`, "f(p, q *int, s []int)"},
		{`for each i, x in s: for each j, y in s where i < j: x != y`, `forall i int :: forall j int :: {view(s)[i], view(s)[j]} 0 <= i && i < len(view(s)) ==> 0 <= j && j < len(view(s)) && i < j ==> view(s)[i] != view(s)[j]`, "f(s []int)"},
		{`for each i, x in s where i != 0: unchanged(x)`, `forall i int :: {view(s)[i]} 0 <= i && i < len(view(s)) && i != 0 ==> view(s)[i] == old(view(s)[i])`, "f(s []int)"},
	}
	for _, r := range rows {
		body := " {}\n"
		emit := func(clause string) string {
			out, refused := translateSrc(t, head+"// @ requires "+clause+"\nfunc "+r.sig+body)
			if len(refused) > 0 {
				t.Fatalf("%s: refused: %v", clause, refused)
			}
			return out
		}
		if got, want := emit(r.sugar), emit(r.old); got != want {
			t.Errorf("%s:\n%s", r.sugar, firstDiff(want, got))
		}
	}
}

// TestSugarRefuses: what the sugar declines to guess, by name.
func TestSugarRefuses(t *testing.T) {
	sugarRoot(t)
	cases := []struct{ src, want string }{
		{"// @ ensures for each v in m: v >= 0\nfunc f(m map[string]int) { _ = m }", "unsupported in f: for each over m, a map"},
		{"var total int\n// @ requires owns(Tree(t))\n// @ ensures owns(Tree(t)) && total(t) >= 0\nfunc f(t *avl.Tree) { _ = t }", "unsupported in f: total is declared by this package (line 7); write sum(t)"},
		{"// @ ensures reads(balance) && balance(t, \"a\") >= 0\nfunc f(t *avl.Tree, balance *int) { _ = t }", "balance is a name of this contract; write bal(t, k)"},
		{"// @ ensures for each x in s: x == k\nfunc f(s []int, k int) { _ = s }", "names k, which it binds as the key"},
		{"// @ requires owns(Tree(t))\n// @ ensures owns(Tree(t))\n// @ ensures for each key k in t: k != \"\"\nfunc f(t *avl.Tree) { _ = t }", "names no balance, so nothing triggers it"},
		{"// @ ensures result3 == 0\nfunc f() (int, int) { return 0, 0 }", "f returns 2 values, so `result3` names none of them"},
	}
	for _, c := range cases {
		got := refusalsFor(t, "import \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/ledger\"\n\n"+c.src)
		if !strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Errorf("no refusal mentioning %q; got:\n  %s", c.want, strings.Join(got, "\n  "))
		}
	}
}

// TestSugarKeepsDeclarations: a word the program declares keeps its
// meaning where it is not called, and `result` of one result is unchanged.
func TestSugarKeepsDeclarations(t *testing.T) {
	src := "package p\n\nvar total int\n\nfunc w() { total = 1 }\n\n// @ ensures total == old(total) && result == x\nfunc f(x int) int { return x }\n"
	got, refused := translateSrc(t, src)
	if len(refused) > 0 {
		t.Fatalf("refused: %v", refused)
	}
	if !strings.Contains(got, "ensures globals().glob_total == old(globals().glob_total) && res0 == x") {
		t.Errorf("total the variable lost its meaning:\n%s", got)
	}
}
