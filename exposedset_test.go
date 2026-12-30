package main

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// TestKeptArgument: an invariant over a variable an entry stores an argument
// into is refused: the caller still holds it (oracle/realms/chalfresh). A type
// of ours that outside code cannot make is no such argument.
func TestKeptArgument(t *testing.T) {
	for _, dir := range []string{"c115-fresh", "c115-fresh_bad"} {
		_, tr := realmRun(t, dir, "v.gno")
		if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "unsupported: invariant sum(tree) == total names tree, which may hold an object a caller passed in") {
			t.Errorf("%s not refused: %v", dir, tr.errs)
		}
	}
	for _, c := range []struct {
		decl, param, clause string
		refused             bool
	}{
		{"type T struct{ N []int }", "*T", "g != nil ==> owns(g.N)", true},
		{"type T struct{ n []int }", "*T", "g != nil ==> owns(g.n)", false},
		{"type u int\n\ntype T struct{ N u }", "*T", "g != nil ==> owns(g.N)", false},
		{"type T []int", "T", "ownsAll(g)", true},
		{"type T struct{ n int }", "[]int", "ownsAll(g)", true},
		{"type T struct{ n int }", "map[string]int", "g != nil ==> has(g, \"a\")", true},
	} {
		src := "// PKGPATH: gno.land/r/gnoprove/realms/kept\n\n// @ invariant " + c.clause + "\npackage kept\n\n" + c.decl +
			"\n\nvar g " + c.param + "\n\nfunc Set(cur realm, x " + c.param + ") {\n\tg = x\n}\n"
		_, tr := translateSrcWithTranslator(t, src)
		got := strings.Contains(strings.Join(tr.errs, "\n"), "an object a caller passed in") ||
			strings.Contains(strings.Join(tr.errs, "\n"), "an argument from outside")
		if got != c.refused {
			t.Errorf("%s, %s: refused %v, want %v: %v", c.decl, c.param, got, c.refused, tr.errs)
		}
	}
}

// TestUnknownShapeIsOut: an expression form the walker does not handle sends
// its operands to top, which is an exit: unknown means out.
func TestUnknownShapeIsOut(t *testing.T) {
	_, tr := realmRun(t, "handout_ok", "v.gno")
	p := newPointsTo()
	w := &ptWalk{t: tr, p: p, fn: "fn:f"}
	e := &gnolang.ArrayTypeExpr{Len: &gnolang.NameExpr{Name: "a"}, Elt: &gnolang.NameExpr{Name: "b"}}
	w.eval(e)
	if got := p.copies[topCell]; !slices.Contains(got, "fn:f:a") || !slices.Contains(got, "fn:f:b") {
		t.Errorf("operands not sent to top: %v", got)
	}
	p.alloc("fn:f:a", "o1", nil)
	p.solve()
	if _, out := p.exposed["o1"]; !out {
		t.Errorf("an object reaching top is not exposed")
	}
}

// TestPackageStateRequiresListed: a permission-only requires over a package
// variable on an entry is an assumption: listed, with its reason or without.
func TestPackageStateRequiresListed(t *testing.T) {
	src := "// PKGPATH: gno.land/r/gnoprove/realms/reqv\npackage reqv\n\ntype C struct{ n int }\n\nvar count = &C{}\n\nvar other = &C{}\n\n" +
		"// @ requires owns(count.n)\n// @ ensures  owns(count.n)\nfunc Bump(cur realm) {\n\tcount.n++\n}\n\n" +
		"// @ requires owns(other.n) // assumed at entry: set at genesis\n// @ ensures  owns(other.n)\nfunc Set(cur realm) {\n\tother.n = 1\n}\n\n" +
		"type T struct{ m int }\n\n// @ requires owns(t.m)\n// @ ensures  owns(t.m)\nfunc (t *T) Inc() {\n\tt.m++\n}\n"
	dir := t.TempDir()
	p := filepath.Join(dir, "v.gno")
	write(t, p, src)
	if _, err := loadRealms(dir); err != nil {
		t.Fatal(err)
	}
	vpr, tr, err := translatePackage([]string{p}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("%v %v", err, tr.errs)
	}
	got := requiresLine(tr.entryRequires([]string{p}, vpr))
	for _, want := range []string{"Bump: owns(count.n) -- assumed at entry: (no reason given)", "Set: owns(other.n) -- assumed at entry: set at genesis"} {
		if !strings.Contains(got, want) {
			t.Errorf("REQUIRES lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "t.m") {
		t.Errorf("a receiver's permission listed: %s", got)
	}
}

// TestLibStoresNoOwnField: /p/ code cannot name the realm's own types, so a
// call handed an own-type object and the tree stores the tree in no field of it.
func TestLibStoresNoOwnField(t *testing.T) {
	_, tr := realmRun(t, "c104d-libfill", "v.gno")
	trees := tr.pt.objectsAt("tree")
	if len(trees) == 0 {
		t.Fatal("no object for tree")
	}
	for _, path := range []string{"h.Pub", "h.priv"} {
		got := tr.pt.objectsAt(path)
		if slices.Contains(got, trees[0]) {
			t.Errorf("%s holds %v, the tree %s too", path, got, trees[0])
		}
	}
}

// TestEveryNodeKindDecided: every statement and expression kind the parser
// produces is modeled, walked as a container (each expression in it is
// evaluated), or sent out; one with operands the walker does not model sends
// them to top.
func TestEveryNodeKindDecided(t *testing.T) {
	stmts := []gnolang.Node{&gnolang.AssignStmt{}, &gnolang.BlockStmt{}, &gnolang.BranchStmt{}, &gnolang.DeclStmt{},
		&gnolang.DeferStmt{}, &gnolang.EmptyStmt{}, &gnolang.ExprStmt{}, &gnolang.ForStmt{}, &gnolang.GoStmt{},
		&gnolang.IfStmt{}, &gnolang.IfCaseStmt{}, &gnolang.IncDecStmt{}, &gnolang.RangeStmt{}, &gnolang.ReturnStmt{},
		&gnolang.SelectStmt{}, &gnolang.SelectCaseStmt{}, &gnolang.SendStmt{}, &gnolang.SwitchStmt{},
		&gnolang.SwitchClauseStmt{}, &gnolang.ValueDecl{}, &gnolang.TypeDecl{}}
	for _, n := range stmts {
		if k := ptStmtKind(n); k != "modeled" && k != "container" && k != "top" {
			t.Errorf("%T: no decision", n)
		}
	}
	for _, n := range []gnolang.Node{&gnolang.GoStmt{}, &gnolang.SelectStmt{}, &gnolang.SelectCaseStmt{}, &gnolang.SendStmt{}} {
		if ptStmtKind(n) != "top" {
			t.Errorf("%T is not sent out", n)
		}
	}
	_, tr := realmRun(t, "handout_ok", "v.gno")
	a, b := &gnolang.NameExpr{Name: "a"}, &gnolang.NameExpr{Name: "b"}
	exprs := []gnolang.Expr{&gnolang.KeyValueExpr{Key: a, Value: b}, &gnolang.ArrayTypeExpr{Len: a, Elt: b},
		&gnolang.MapTypeExpr{Key: a, Value: b}}
	for _, e := range exprs {
		modeled := false
		for _, k := range ptExprKinds {
			modeled = modeled || reflect.TypeOf(k) == reflect.TypeOf(e)
		}
		if modeled {
			continue
		}
		p := newPointsTo()
		w := &ptWalk{t: tr, p: p, fn: "fn:f"}
		w.eval(e)
		if got := p.copies[topCell]; !slices.Contains(got, "fn:f:a") || !slices.Contains(got, "fn:f:b") {
			t.Errorf("%T: operands not sent out: %v", e, got)
		}
	}
	p := newPointsTo()
	w := &ptWalk{t: tr, p: p, fn: "fn:f"}
	w.toTop(&gnolang.SendStmt{Chan: a, Value: b})
	if got := p.copies[topCell]; !slices.Contains(got, "fn:f:b") {
		t.Errorf("a send's value is not sent out: %v", got)
	}
}
