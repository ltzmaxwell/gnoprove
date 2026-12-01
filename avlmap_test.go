package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func setGnoRoot(t *testing.T) {
	if here, err := filepath.Abs("avlmap_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
}

// TestAvlMapRoutes: a tree field of the `use "avl/map" S` struct goes to
// avl/map's contracts under MapTree; any other tree keeps avl/ledger's.
func TestAvlMapRoutes(t *testing.T) {
	setGnoRoot(t)
	got, refused := translateSrc(t, "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/map\" L\n"+
		"type L struct{ m avl.Tree }\ntype B struct{ b avl.Tree }\n"+
		"// @ requires reads(l.m) && owns(MapTree(l.m)) && reads(x.b) && owns(Tree(x.b))\n"+
		"// @ ensures  reads(l.m) && owns(MapTree(l.m)) && reads(x.b) && owns(Tree(x.b))\n"+
		"// @ ensures  for each k, v in l.m where k != \"a\": v == old(v)\n"+
		"func put(l *L, x *B, a address) { l.m.Set(\"a\", a); x.b.Set(\"a\", int64(1)) }\n")
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, want := range []string{
		"avl_Tree_Set_L(l.L_m, Seq(97), boxN_address(a))",
		"avl_Tree_Set_g(x.B_b, Seq(97), boxN_int64(1))",
		"{stored(l.L_m, k)}",
		"predicate MapTree(t: Ref)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in the output", want)
		}
	}
}

func TestAvlMapRefuses(t *testing.T) {
	setGnoRoot(t)
	head := "import \"gno.land/p/nt/avl/v0\"\n"
	for _, c := range []struct{ name, body, want string }{
		{"not a struct", "// @ use \"avl/map\" N\ntype N int", "N is not a struct"},
		{"not declared", "// @ use \"avl/map\" Q", "Q is not a type this package declares"},
		{"a second struct", "// @ use \"avl/map\" A\n// @ use \"avl/map\" C\ntype A struct{ t avl.Tree }\ntype C struct{ t avl.Tree }",
			"a second `use \"avl/map\" C`"},
		{"a method the model lacks", "// @ use \"avl/map\" A\ntype A struct{ t avl.Tree }\n// @ requires reads(a.t) && reads(MapTree(a.t))\nfunc f(a *A) bool { return a.t.Iterate(\"\", \"\", nil) }",
			"calling Iterate on t, a tree of the avl/map struct A, is unsupported"},
		{"a pointer tree field", "// @ use \"avl/map\" P\ntype P struct{ a *avl.Tree; b *avl.Tree }",
			"only if it is the package's only *avl.Tree, and the package also has field P.b"},
		{"a narrowing conversion", "// @ ensures result == int8(a)\nfunc g(a int) int { return a }",
			"the conversion int8(a) is unsupported"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(refusalsFor(t, head+c.body), "\n")
			if !strings.Contains(got, c.want) {
				t.Errorf("want %q among:\n%s", c.want, got)
			}
		})
	}
}

// TestAvlMapPtrFixtures: the pointer field guard refuses every way a tree
// could enter besides a fresh NewTree.
// TestAvlMapRefillExhalesTree: writing a fresh NewTree to the guarded map
// field must first exhale the ledger Tree it just created (or bal/sum/count
// would still read the untouched ledger), and a nil write must not refill.
func TestAvlMapRefillExhalesTree(t *testing.T) {
	setGnoRoot(t)
	got, refused := translateSrc(t, "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/map\" S\n"+
		"type S struct{ a *avl.Tree }\n"+
		"func fresh(s *S) { s.a = avl.NewTree() }\n"+
		"func drop(s *S) { s.a = nil }\n")
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	if !strings.Contains(got, "exhale acc(Tree(s.S_a))") || !strings.Contains(got, "inhale acc(MapTree(s.S_a))") {
		t.Errorf("a fresh NewTree write must exhale Tree then inhale MapTree:\n%s", got)
	}
	if strings.Index(got, "exhale acc(Tree(s.S_a))") > strings.Index(got, "inhale acc(MapTree(s.S_a))") {
		t.Errorf("the Tree exhale must precede the MapTree inhale:\n%s", got)
	}
	// drop must not refill a nil write with MapTree: only fresh inhales it.
	if n := strings.Count(got, "inhale acc(MapTree(s.S_a))"); n != 1 {
		t.Errorf("a nil write must not inhale MapTree (count %d):\n%s", n, got)
	}
}

func TestAvlMapPtrFixtures(t *testing.T) {
	setGnoRoot(t)
	for _, c := range []struct{ file, want string }{
		{"testdata/avlmapptr/assigned/v.gno", "gives it a value that may alias"},
		{"testdata/avlmapptr/param/v.gno", "a parameter or result of take"},
		{"testdata/avlmapptr/pkgvar/v.gno", "package variable g"},
		{"testdata/avlmapptr/literal/v.gno", "fills a with a value that may alias"},
	} {
		t.Run(c.file, func(t *testing.T) {
			_, tr, err := translatePackage([]string{c.file}, false)
			if err != nil {
				t.Fatalf("translate: %v", err)
			}
			got := strings.Join(tr.refusals(), "\n")
			if !strings.Contains(got, c.want) {
				t.Errorf("want %q among:\n%s", c.want, got)
			}
		})
	}
}

// TestNamedBasicBox: an address in an interface is tagged address, not
// string, so asserting it back as a string cannot pass.
func TestNamedBasicBox(t *testing.T) {
	got, refused := translateSrc(t, "package p\n\ntype ID string\n\n"+
		"// @ ensures result == any(a)\nfunc box(a address) any { return a }\n"+
		"func back(x any) ID { return x.(ID) }\nfunc str(x any) string { return x.(string) }\n")
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, want := range []string{"res0 := boxN_address(a)", "ensures res0 == boxN_address(a)", "domain BoxNamed_address", "typeOf(x) == -3"} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in the output", want)
		}
	}
	if strings.Contains(got, "boxStr(a)") {
		t.Error("an address boxed as a string")
	}
}

// TestGuardedAssertion: x.(T) on the right of && is asserted only under
// the left operand, as the VM evaluates it.
func TestGuardedAssertion(t *testing.T) {
	got, _ := translateSrc(t, "package p\n\nfunc f(x any) bool { return x != nil && x.(int) == 1 }\n")
	if !strings.Contains(got, "assert ((x != null)) ==> typeOf(x) == -1") {
		t.Errorf("the assertion is not guarded:\n%s", got[strings.Index(got, "method f("):])
	}
}

// TestHeldTermsQuantified: a slice's quantified permission is one held term,
// whatever its bound variable is named; shares sum over the requires.
func TestHeldTermsQuantified(t *testing.T) {
	head := "requires acc(s.slice_arr) && (forall q0: Int :: { aloc(s.slice_arr, q0) } 0 <= q0 ==> acc(aloc(s.slice_arr, q0).elem_Ref))\n" +
		"ensures acc(s.slice_arr) && (forall q1: Int :: { aloc(s.slice_arr, q1) } 0 <= q1 ==> acc(aloc(s.slice_arr, q1).elem_Ref))\n"
	held := heldTerms(head)
	n := 0
	for _, h := range held {
		if strings.HasPrefix(h, quantPrefix) {
			n++
		}
		if strings.Contains(h, "acc(aloc(") && !strings.HasPrefix(h, quantPrefix) {
			t.Errorf("a quantified permission split: %q", h)
		}
	}
	if n != 1 {
		t.Errorf("want one quantified term, got %d in %q", n, held)
	}
	if got := heldShare([]string{"acc(P(x), 1/2)", "acc(P(x), 1/4)", "acc(Q(x))"}, "P(x)"); got != "6/8" {
		t.Errorf("heldShare = %q, want 6/8", got)
	}
}

// TestTypeInvariantAtReentryInHelper: a non-entry method holding a *T with
// a type invariant owes it at a call through an interface, and gets it back.
func TestTypeInvariantAtReentryInHelper(t *testing.T) {
	got, refused := translateSrc(t, "package p\n\ntype Hook interface{ Run() }\n\n"+
		"// @ invariant C: c.n >= 0\ntype C struct{ n int; h Hook }\n\n"+
		"func (c *C) Bump() { c.bump() }\n\n"+
		"// @ requires owns(c.n) && reads(c.h) && c.n >= 0\n// @ ensures  owns(c.n) && reads(c.h)\n"+
		"func (c *C) bump() { c.n = c.n + 1; c.h.Run() }\n")
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	m := got[strings.Index(got, "method C_bump("):]
	if !strings.Contains(m, "assert c.C_n >= 0 // "+reentryOwes) || !strings.Contains(m, "inhale c.C_n >= 0 // every entry") {
		t.Errorf("C.bump does not owe the invariant at Hook.Run:\n%s", m[:min(len(m), 1500)])
	}
}

// TestAvlPkgMap: `use "avl/pkgmap"` models a package-level avl.Tree as a
// value map. The body keeps the assumed methods; a contract names Get and
// Has through the pure function treeStored, because a Viper method is not a
// term there. The negative fixtures pin that a type assertion is asserted,
// not assumed, and that a Set in a contract is refused.
func TestAvlPkgMap(t *testing.T) {
	setGnoRoot(t)
	got, tr, err := translatePackage([]string{"testdata/avlpkgmap/ok/v.gno"}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refusals := tr.refusals(); len(refusals) != 0 {
		t.Fatalf("refused: %v", refusals)
	}
	for _, want := range []string{
		"predicate Tree(t: Ref)",
		"function treeStored(t: Ref, key: Seq[Int]): Ref",
		"avl_Tree_Set_g(glob_t(), Seq(115), boxStr(s))",
		"avl_Tree_Get(glob_t(), Seq(115))",
		"treeStored(glob_t(), Seq(115)) == boxStr(s)",
		"old((treeStored(glob_t(), Seq(115)) != null))",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q in the output", want)
		}
	}
	_, bad, err := translatePackage([]string{"testdata/avlpkgmap/bad/v.gno"}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if why := strings.Join(bad.refusals(), "\n"); !strings.Contains(why, "calling Set in a specification is unsupported") {
		t.Errorf("a Set in a contract must be refused, got:\n%s", why)
	}
	// A wrong-type read and a type assertion on a plain interface are checked
	// by the body's assert, never downgraded to an assume.
	for _, c := range []struct{ file, want string }{
		{"testdata/avlpkgmap/bad/asserted.gno", "assert typeOf(v) == -3"},
		{"testdata/avlpkgmap/bad/takeany.gno", "assert typeOf(x) == -3"},
	} {
		out, tr, err := translatePackage([]string{c.file}, false)
		if err != nil {
			t.Fatalf("translate %s: %v", c.file, err)
		}
		if refusals := tr.refusals(); len(refusals) != 0 {
			t.Fatalf("%s refused: %v", c.file, refusals)
		}
		if !strings.Contains(out, c.want) {
			t.Errorf("%s does not emit %q:\n%s", c.file, c.want, out)
		}
		if strings.Contains(out, "assume typeOf(") {
			t.Errorf("%s assumes a type assertion:\n%s", c.file, out)
		}
	}
	// A use with no package-level tree has nothing to model.
	_, why := translateSrc(t, "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/pkgmap\"\n\nfunc f() int { return 0 }\n")
	if got := strings.Join(why, "\n"); !strings.Contains(got, "needs a package-level *avl.Tree variable") {
		t.Errorf("want the missing-tree refusal among:\n%s", got)
	}
}

// TestAvlPkgMapModelIsPerPackage: the tree model is one per package, chosen
// before any file is expanded, so a file sorted first cannot expand the
// implied avl/ledger and make a sibling's avl/pkgmap declare Tree twice.
func TestAvlPkgMapModelIsPerPackage(t *testing.T) {
	setGnoRoot(t)
	got, tr, err := translatePackage([]string{
		"testdata/avlpkgmap/twofile/a.gno",
		"testdata/avlpkgmap/twofile/b.gno",
	}, false)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if refusals := tr.refusals(); len(refusals) != 0 {
		t.Fatalf("refused: %v", refusals)
	}
	if n := strings.Count(got, "predicate Tree("); n != 1 {
		t.Errorf("Tree is declared %d times, want once:\n%s", n, got)
	}
}
