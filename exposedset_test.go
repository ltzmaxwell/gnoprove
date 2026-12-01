package main

import (
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// TestFreshPremise: an invariant over a variable an entry stores an argument
// into is premised (T115), not refused; one that may also hold another realm's
// result is refused.
func TestFreshPremise(t *testing.T) {
	_, tr := realmRun(t, "c115-fresh", "v.gno")
	if got := strings.Join(tr.errs, "\n"); strings.Contains(got, "unsupported") {
		t.Fatalf("c115-fresh refused: %v", tr.errs)
	}
	if got := runPremisesLine(tr); !strings.Contains(got, "fresh") || !strings.Contains(got, "tree") {
		t.Errorf("c115-fresh PREMISES lacks the fresh-argument premise over tree:\n%s", got)
	}
	_, trb := realmRun(t, "c115-fresh_bad", "v.gno")
	if got := strings.Join(trb.errs, "\n"); !strings.Contains(got, "unsupported: invariant sum(tree) == total names tree, which may hold an object from another realm (a library result, a realm call's result or a holder's write) that changes between transactions; drop it or restate it over what this realm allocates") {
		t.Errorf("c115-fresh_bad not refused: %v", trb.errs)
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

// TestLibStoreExportedOnly: /p/ code runs under the realm's context, so a
// call handed an own-type object and the tree may store the tree into the
// object's exported field, never into an unexported one.
func TestLibStoreExportedOnly(t *testing.T) {
	_, tr := realmRun(t, "c104d-libfill", "v.gno")
	trees := tr.pt.objectsAt("tree")
	if len(trees) == 0 {
		t.Fatal("no object for tree")
	}
	for _, path := range []string{"h.Pub", "h.priv"} {
		got := tr.pt.objectsAt(path)
		want := path == "h.Pub"
		if slices.Contains(got, trees[0]) != want {
			t.Errorf("%s holds %v; tree %s, want reached %v", path, got, trees[0], want)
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
