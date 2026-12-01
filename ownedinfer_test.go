package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gnolang/gno/gnovm/pkg/gnolang"
)

// TestOwnedThroughContracts: the getter's result, the helper's parameter and
// the loop's local are owned by inference, and each call asserts it.
func TestOwnedThroughContracts(t *testing.T) {
	g := realmText(t, "chal-getter", "v.gno")
	for _, want := range []string{
		"inhale rlm(tmp0) == 1 // inferred: ensures owned(result) of get",
		"requires rlm(p) == 1 // inferred: owned(p)",
		"invariant rlm(r) == 1 // inferred: owned(r)",
	} {
		if !strings.Contains(g, want) {
			t.Errorf("chal-getter: no %q:\n%s", want, g)
		}
	}
	fv := realmText(t, "chal-getter_fv", "v.gno")
	if strings.Count(fv, "// inferred: owned(p) of ") != 2 {
		t.Errorf("chal-getter_fv: the function value and method value calls do not both assert owned(p):\n%s", fv)
	}
	bad := realmText(t, "chal-getter_fv_bad", "v.gno")
	if !strings.Contains(bad, "assert rlm(p) == 1 // inferred: owned(p) of helper") {
		t.Errorf("chal-getter_fv_bad: the outside pointer is not checked at the call:\n%s", bad)
	}
}

// TestOwnedNotInferred: a way in nothing asserts (a value held outside, a
// library callback, an exported function) or a result that may be ext.
func TestOwnedNotInferred(t *testing.T) {
	head := "// PKGPATH: gno.land/r/x/oi\n\npackage oi\n\nimport (\n\t\"gno.land/p/nt/grc721/royalty/v0\"\n\t\"gno.land/p/nt/ufmt/v0\"\n)\n\nvar _ = ufmt.Sprintf\n\n"
	for name, src := range map[string]string{
		"held outside": "func helper(p *royalty.RoyaltyInfo) { p.Bps = 1 }\n\nfunc H() func(*royalty.RoyaltyInfo) { return helper }\n",
		"exported":     "func Helper(p *royalty.RoyaltyInfo) { p.Bps = 1 }\n",
		"reassigned":   "func helper(p *royalty.RoyaltyInfo) { p = &royalty.RoyaltyInfo{}; p.Bps = 1 }\n\nfunc F(cur realm) { helper(nil) }\n",
		"lib handed":   "type H struct{ R *royalty.RoyaltyInfo }\n\nvar h = &H{R: &royalty.RoyaltyInfo{}}\n\nfunc get() *royalty.RoyaltyInfo { return h.R }\n\nfunc F(cur realm) {\n\t_ = ufmt.Sprintf(\"%v\", h)\n\tr := get()\n\tr.Bps = 1\n}\n",
		"ext result":   "var box = &royalty.RoyaltyInfo{}\n\nfunc get(b bool, q *royalty.RoyaltyInfo) *royalty.RoyaltyInfo {\n\tif b {\n\t\treturn q\n\t}\n\treturn box\n}\n\nfunc F(cur realm, q *royalty.RoyaltyInfo) {\n\tr := get(true, q)\n\tr.Bps = 1\n}\n",
	} {
		dir, err := os.MkdirTemp("testdata", "oi-") // imports resolve from the tree
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		p := filepath.Join(dir, "oi.gno")
		if err := os.WriteFile(p, []byte(head+src), 0o644); err != nil {
			t.Fatal(err)
		}
		got, tr, err := translatePackage([]string{p}, false)
		if err != nil || len(tr.errs) > 0 {
			t.Errorf("%s: %v %v", name, err, tr.errs)
			continue
		}
		if strings.Contains(got, "// inferred:") || tr.inferredLine() != "" {
			t.Errorf("%s: an owned clause was inferred:\n%s", name, got)
		}
	}
}

// TestOwnedNote: a failure on an inferred clause names it on the error's line.
func TestOwnedNote(t *testing.T) {
	vpr := "method helper(p: Ref)\n  requires rlm(p) == 1 // inferred: owned(p)\n{\n}\n\nmethod Leak(p: Ref)\n{\n  helper(p)\n}\n"
	line := "The precondition of method helper might not hold. Assertion rlm(p) == 1 might not hold. (v.vpr@8.3)"
	if n := ownedNote(line, "helper(p)", vpr); !strings.Contains(n, "owned(p)") {
		t.Errorf("precondition: %q", n)
	}
	if n := ownedNote("Assert might fail. Assertion rlm(p) == 1 might not hold.", "assert rlm(p) == 1 // inferred: owned(p) of helper, which this call may run", ""); !strings.Contains(n, "owned(p) of helper") {
		t.Errorf("value call: %q", n)
	}
}

// TestOwnedNeedsWholePackage: translated alone, a file whose package has
// another file infers nothing (that file's flows and calls are unseen);
// translated together, the helper owes owned(p).
func TestOwnedNeedsWholePackage(t *testing.T) {
	dir, err := os.MkdirTemp("testdata", "oi-") // imports resolve from the tree
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	head := "// PKGPATH: gno.land/r/x/two\n\npackage two\n\nimport \"gno.land/p/nt/grc721/royalty/v0\"\n\n"
	a, b := filepath.Join(dir, "a.gno"), filepath.Join(dir, "b.gno")
	if err := os.WriteFile(a, []byte(head+"func helper(p *royalty.RoyaltyInfo) { p.Bps = 1 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte(head+"func F(cur realm, p *royalty.RoyaltyInfo) { helper(p) }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	alone, tr, err := translatePackage([]string{a}, false)
	if err != nil || len(tr.errs) > 0 || strings.Contains(alone, "inferred: owned(p)") {
		t.Errorf("a.gno alone: %v %v\n%s", err, tr.errs, alone)
	}
	both, tr, err := translatePackage([]string{a, b}, false)
	if err != nil || len(tr.errs) > 0 || !strings.Contains(both, "requires rlm(p) == 1 // inferred: owned(p)") {
		t.Errorf("a.gno and b.gno: %v %v\n%s", err, tr.errs, both)
	}
}

// TestOwnedMethodExpression: through (*T).set the receiver is the first
// argument: its owned(t) is asserted there, and p infers nothing.
func TestOwnedMethodExpression(t *testing.T) {
	dir, err := os.MkdirTemp("testdata", "oi-") // imports resolve from the tree
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	src := "// PKGPATH: gno.land/r/x/mx\n\npackage mx\n\nimport \"gno.land/p/nt/grc721/royalty/v0\"\n\ntype T struct{ n int }\n\n" +
		"func (t *T) set(p *royalty.RoyaltyInfo) {\n\tp.Bps = 1\n\tt.n = 2\n}\n\n" +
		"func F(cur realm) {\n\tf := (*T).set\n\tx := &T{}\n\tr := &royalty.RoyaltyInfo{}\n\tf(x, r)\n}\n"
	p := filepath.Join(dir, "m.gno")
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	got, tr, err := translatePackage([]string{p}, false)
	if err != nil || len(tr.errs) > 0 {
		t.Fatalf("%v %v", err, tr.errs)
	}
	if !strings.Contains(got, "assert rlm(x) == 1 // inferred: owned(t) of (*T).set") || strings.Contains(got, "owned(p)") {
		t.Errorf("want owned(t) asserted on x and no owned(p):\n%s", got)
	}
}

// TestOwnedChallenger110: a value call's argument reaches the held literal's
// or function's parameter, so no getter over what it stored is owned.
func TestOwnedChallenger110(t *testing.T) {
	for _, d := range []string{"c110-litcap", "c110-litstore", "c110-pkglit", "c110-litfield", "c110-fvstore", "c110-mvstore", "c110b-valstruct", "c110b-valstruct_ann", "c110b-arrval", "c110c-ptrapp", "c110c-sliceapp", "c110c-rangev"} {
		if s := realmText(t, d, "v.gno"); strings.Contains(s, "ensures owned(result)") {
			t.Errorf("%s: owned(result) inferred over a cell an outside pointer reaches:\n%s", d, s)
		}
	}
}

// TestOwnedLibResult_T223: pager.NewPager takes a named non-empty interface,
// which may carry a function the forget cannot name, so T219's sound gate
// refuses the call. The owned(result) property it used to pin was a false
// proof over a translation that under-forgot.
func TestOwnedLibResult_T223(t *testing.T) {
	head := "// PKGPATH: gno.land/r/x/lr\n\npackage lr\n\nimport (\n\t\"gno.land/p/nt/avl/pager/v0\"\n\t\"gno.land/p/nt/avl/v0\"\n)\n\n"
	for name, src := range map[string]string{
		"direct": "var own = avl.NewTree()\n\nfunc get(c bool, q *avl.Tree) *avl.Tree {\n\tif c {\n\t\treturn pager.NewPager(q, 10, false).Tree\n\t}\n\treturn own\n}\n\nfunc F(cur realm, q *avl.Tree) { _ = get(true, q) }\n",
		"pkgvar": "var pg *pager.Pager\n\nfunc Set(cur realm, q *avl.Tree) { pg = pager.NewPager(q, 10, false) }\n\nfunc get() *avl.Tree { return pg.Tree }\n\nfunc F(cur realm) { _ = get() }\n",
	} {
		dir, err := os.MkdirTemp("testdata", "oi-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		p := filepath.Join(dir, "lr.gno")
		if err := os.WriteFile(p, []byte(head+src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) { wantFuncValueRefusal(t, tr.errs) })
	}
}

// TestOwnedLibResult: the same fixture, pinned for the T228 reading: the
// hand-off is now refused rather than proved about a model that under-forgot.
func TestOwnedLibResult(t *testing.T) {
	head := "// PKGPATH: gno.land/r/x/lr\n\npackage lr\n\nimport (\n\t\"gno.land/p/nt/avl/pager/v0\"\n\t\"gno.land/p/nt/avl/v0\"\n)\n\n"
	for _, src := range map[string]string{
		"direct": "var own = avl.NewTree()\n\nfunc get(c bool, q *avl.Tree) *avl.Tree {\n\tif c {\n\t\treturn pager.NewPager(q, 10, false).Tree\n\t}\n\treturn own\n}\n\nfunc F(cur realm, q *avl.Tree) { _ = get(true, q) }\n",
		"pkgvar": "var pg *pager.Pager\n\nfunc Set(cur realm, q *avl.Tree) { pg = pager.NewPager(q, 10, false) }\n\nfunc get() *avl.Tree { return pg.Tree }\n\nfunc F(cur realm) { _ = get() }\n",
	} {
		dir, err := os.MkdirTemp("testdata", "oi-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		p := filepath.Join(dir, "lr.gno")
		if err := os.WriteFile(p, []byte(head+src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, tr, err := translatePackage([]string{p}, false)
		if err != nil {
			t.Fatal(err)
		}
		wantFuncValueRefusal(t, tr.errs)
	}
}

// TestOwnedHeldByHolder: a /p/ object handed out may be written by its holder
// (borrow rule #2), a literal handed out called with anything: get over them
// infers nothing (c110d); Post0, an own allocation, may keep its clause.
func TestOwnedHeldByHolder(t *testing.T) {
	for _, d := range []string{"c110d-pheld", "c110d-litparam"} {
		if s := realmText(t, d, "v.gno"); strings.Contains(s, "ensures owned(result) of get") {
			t.Errorf("%s: get inferred owned:\n%s", d, s)
		}
	}
}

// TestOwnedShadowing: a parameter or local named like a package variable or
// function is that local (c110e): get infers nothing, and the call in
// c110e-shadow's get goes through the hook value, not to mk.
func TestOwnedShadowing_T223(t *testing.T) {
	t.Skip("T235: still skipped: 18: an opaque call may write through res0: an opaque call may write through its boards_Board argument, a self-referring type, whose reach the model cannot bound")
	for _, d := range []string{"c110e-param", "c110e-shadow"} {
		if s := realmText(t, d, "v.gno"); strings.Contains(s, "ensures owned(result) of get") || strings.Contains(s, "inferred: ensures owned(result) of get") {
			t.Errorf("%s: get inferred owned:\n%s", d, s)
		}
	}
	s := realmText(t, "c110e-shadow", "v.gno")
	i := strings.Index(s, "method get(")
	body := s[i : i+strings.Index(s[i:], "\n}\n")]
	if strings.Contains(body, ":= mk()") || !strings.Contains(body, "fnvalue_") {
		t.Errorf("get calls mk, not the hook value:\n%s", body)
	}
}

// TestOwnedShadowing: what is true under the opaque-call forget (T228); the old
// property waits in TestOwnedShadowing_T223.
func TestOwnedShadowing(t *testing.T) {
	_, tr := realmRun(t, "c110e-shadow", "v.gno")
	wantOpaqueRefusal(t, tr.errs, "self-referring type")
}

// TestResolverInnermost: over every fixture and corpus excerpt, a name
// go/types binds to a local is never read as a package variable or function
// by the points-to walker, and one it binds to a package variable always is.
func TestResolverInnermost(t *testing.T) {
	checked := 0
	dirs, _ := os.ReadDir("testdata/realms")
	var runs [][]string
	for _, d := range dirs {
		fs, _ := filepath.Glob(filepath.Join("testdata/realms", d.Name(), "*.gno"))
		for _, f := range fs {
			runs = append(runs, []string{filepath.Join("testdata/realms", d.Name()), f})
		}
	}
	for _, f := range corpusExcerpts() {
		runs = append(runs, []string{"", f})
	}
	for _, r := range runs {
		if r[0] != "" {
			if _, err := loadRealms(r[0]); err != nil {
				continue
			}
		} else {
			realmFiles, realmFileSet = map[string]string{}, map[string]bool{}
		}
		_, tr, err := translatePackage([]string{r[1]}, false)
		if err != nil || tr.pt == nil || tr.ti == nil {
			continue
		}
		w := &ptWalk{t: tr, p: newPointsTo(), fn: "fn:x"}
		for _, fd := range tr.ptFuncs {
			gnolang.Transcribe(fd, func(_ []gnolang.Node, _ gnolang.TransField, _ int, n gnolang.Node, st gnolang.TransStage) (gnolang.Node, gnolang.TransCtrl) {
				x, ok := n.(*gnolang.NameExpr)
				if !ok || st != gnolang.TRANS_ENTER {
					return n, gnolang.TRANS_CONTINUE
				}
				c := w.localCell(x)
				switch {
				case tr.ti.isLocalVar(x.GetSpan()) && !strings.HasPrefix(c, "fn:x:"):
					t.Errorf("%s:%d: local %s read as %q", r[1], x.GetSpan().Pos.Line, x.Name, c)
				case tr.ti.isGlobal(x.GetSpan()) && c != "var:"+string(x.Name):
					t.Errorf("%s:%d: package variable %s read as %q", r[1], x.GetSpan().Pos.Line, x.Name, c)
				}
				checked++
				return n, gnolang.TRANS_CONTINUE
			})
		}
	}
	if checked < 1000 {
		t.Errorf("only %d names checked", checked)
	}
}
