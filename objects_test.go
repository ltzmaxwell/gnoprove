package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestObjectsRefuses: avl/objects refuses by name what its model does not
// own, rather than proving something about a different program.
func TestObjectsRefuses(t *testing.T) {
	if here, err := filepath.Abs("objects_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	head := "import \"gno.land/p/nt/avl/v0\"\n// @ use \"avl/objects\" O\nvar objs avl.Tree\n" +
		"// @ requires has(objs, \"a\")\nfunc peek() any { return objs.Get(\"a\") }\n"
	for _, c := range []struct{ name, body, want string }{
		{"a sliced array in T", "type O struct{ a [2]int }",
			"its field a is an array"},
		{"a nested tree in T", "type O struct{ t avl.Tree }",
			"its field t is a nested tree"},
		{"a second value type", "type O struct{ n int }\ntype P struct{ n int }\n// @ use \"avl/objects\" P",
			"a second `use \"avl/objects\" P`"},
		{"a value that is not a *T", "type O struct{ n int }\nfunc put() { objs.Set(\"a\", 1) }",
			"storing a value that is not statically a *O"},
		{"a method the model does not have", "type O struct{ n int }\nfunc at() (string, any) { return objs.GetByIndex(0) }",
			"calling GetByIndex on objs, a tree of *O objects, is unsupported"},
		{"a field permission beside the tree's", "type O struct{ n int }\n// @ requires acc(o.n)\nfunc Put(o *O) { objs.Set(\"a\", o) }",
			"a permission to o's fields beside the tree's"},
		{"a Mem_T of the file's own", "type O struct{ n int }\n/*@\npredicate Mem_O(o *O) { acc(o.n) }\n@*/",
			"the file declares its own Mem_O"},
		{"a re-entering call at half share", "// @ invariant forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).n >= 0\ntype O struct{ n int; fn func() }\nfunc (o *O) Peek() int { o.fn(); return o.n }",
			"a call that may re-enter is unsupported in O_Peek, which holds the tree objs of objects at half share"},
		{"a deferred re-entering call at half share", "// @ invariant forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).n >= 0\ntype O struct{ n int; fn func() }\nfunc (o *O) Peek() int { defer o.fn(); return o.n }",
			"a call that may re-enter is unsupported in O_Peek, which holds the tree objs of objects at half share"},
		{"no type named", "type O struct{ n int }\n// @ use \"avl/objects\"",
			"names the type it holds"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(refusalsFor(t, head+c.body), "\n")
			if !strings.Contains(got, c.want) {
				t.Errorf("want %q among:\n%s", c.want, got)
			}
		})
	}
}

// TestObjectsCarried: a reader gets half the objects and a wildcard on the
// tree global, a writer of a held object's field gets them whole, the held
// receiver is tied to the tree by keyOf, and a func field is not owned.
func TestObjectsCarried(t *testing.T) {
	if here, err := filepath.Abs("objects_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	got, refused := translateSrc(t, "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n\n// @ use \"avl/objects\" O\n"+
		"// @ invariant forall k string :: {obj(objs, k)} has(objs, k) ==> obj(objs, k).n >= 0\n"+
		"var objs avl.Tree\ntype O struct{ n int; f func() }\n"+
		"func get(key string) any { return objs.Get(key) }\nfunc (o *O) Bump() { o.n = o.n + 1 }\n"+
		"func at(k string) any { return objs.Get(k) }\nfunc At(k string) bool { return objs.Has(k) }\n")
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, want := range []string{
		"method get(key: Seq[Int]) returns (res0: Ref)\n  requires acc(globals().glob_objs, wildcard) && acc(TreeOf_O(globals().glob_objs), 1/2)",
		"has(globals().glob_objs, k) ==> acc(obj(globals().glob_objs, k).O_n, 1/2) && acc(obj(globals().glob_objs, k).O_f, 1/2))",
		"method O_Bump(o: Ref, held_o: Bool)\n  requires acc(globals().glob_objs, wildcard) && acc(TreeOf_O(globals().glob_objs)) &&",
		// Held, or the caller's own: no case is assumed away.
		"requires held_o ==> has(globals().glob_objs, keyOf(globals().glob_objs, o)) && obj(globals().glob_objs, keyOf(globals().glob_objs, o)) == o",
		"requires !held_o && o != null ==> (acc(o.O_n) && acc(o.O_f))",
		"ensures  !held_o && o != null && !(has(globals().glob_objs, keyOf(globals().glob_objs, o)) && obj(globals().glob_objs, keyOf(globals().glob_objs, o)) == o) ==> (acc(o.O_n) && acc(o.O_f))",
		// Nil owns nothing: the access through it is a panic, ending the path.
		"  if (o == null) { assume false }\n  inhale inI64(o.O_n)\n  o.O_n :=",
		// A user invariant's bound k beside a parameter k is renamed.
		"requires (forall k_obj: Seq[Int] :: {obj(globals().glob_objs, k_obj)} (has(globals().glob_objs, k_obj) ==> obj(globals().glob_objs, k_obj).O_n >= 0))",
		"method avl_Tree_Get_O(",
		// Viper refuses a bound k beside a parameter k.
		"(forall k_obj: Seq[Int] :: {obj(globals().glob_objs, k_obj)}",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if !strings.Contains(got, ".O_f") {
		t.Error("the func field is not owned by Mem_O")
	}
}

// TestObjectsOpaque: an imported pointer type is held opaque -- identity
// only, no Mem, and a claim about one of its fields reads an uninterpreted
// function so the proof fails naming the field.
func TestObjectsOpaque_T223(t *testing.T) {
	t.Skip("T235: still skipped: 12: an opaque call may write through x: a contract-less call may write through its grc20_Token argument, whose reach the model cannot bound")
	if here, err := filepath.Abs("objects_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	head := "package p\n\nimport (\n\t\"gno.land/p/nt/avl/v0\"\n\t\"gno.land/p/nt/grc20/v0\"\n)\n\n" +
		"// @ use \"avl/objects\" grc20.Token\n" +
		"// @ invariant forall k string :: {obj(reg, k)} has(reg, k) ==> obj(reg, k) != nil\n" +
		"var reg avl.Tree\n"
	got, refused := translateSrc(t, head+
		"func Put(key string, tok *grc20.Token) { if tok == nil { panic(\"nil\") }; reg.Set(key, tok) }\n"+
		"func Name(key string) string { x := reg.Get(key); if x == nil { return \"\" }; return x.(*grc20.Token).GetName() }\n")
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	for _, want := range []string{
		"predicate TreeOf_grc20_Token",
		"function isT_grc20_Token",
		"method avl_Tree_Set_grc20_Token",
		// No Mem term for the opaque object: the second quantifier is true.
		"has(globals().glob_reg, k) ==> true",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(got, "grc20_Token_name") {
		t.Error("a field of the opaque type is treated as owned")
	}
	field, refused := translateSrc(t, head+
		"// @ ensures tok.name == \"\"\nfunc Field(tok *grc20.Token) { _ = tok }\n")
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	if !strings.Contains(field, "unsupported_field_grc20_Token_name") {
		t.Error("a claim about an opaque field is not uninterpreted")
	}
}

// TestObjectsOpaque: what is true under the opaque-call forget (T228); the old
// property waits in TestObjectsOpaque_T223.
func TestObjectsOpaque(t *testing.T) {
	if here, err := filepath.Abs("objects_test.go"); err == nil && gnoRoot(here) != "" {
		t.Setenv("GNOROOT", gnoRoot(here))
	}
	head := "package p\n\nimport (\n\t\"gno.land/p/nt/avl/v0\"\n\t\"gno.land/p/nt/grc20/v0\"\n)\n\n" +
		"// @ use \"avl/objects\" grc20.Token\n" +
		"// @ invariant forall k string :: {obj(reg, k)} has(reg, k) ==> obj(reg, k) != nil\n" +
		"var reg avl.Tree\n"
	got, refused := translateSrc(t, head+
		"func Put(key string, tok *grc20.Token) { if tok == nil { panic(\"nil\") }; reg.Set(key, tok) }\n"+
		"func Name(key string) string { x := reg.Get(key); if x == nil { return \"\" }; return x.(*grc20.Token).GetName() }\n")
	_ = got
	wantOpaqueRefusal(t, refused, "whose reach the model cannot bound")
}
