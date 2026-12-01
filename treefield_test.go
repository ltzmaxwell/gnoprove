package main

import (
	"strings"
	"testing"
)

// TestTreeFieldReads: a tree predicate on a field is granted together with
// the read of the field that names it, and the read comes first. A value's
// parts have no location, and a bare field read never stands in for the tree.
func TestTreeFieldReads(t *testing.T) {
	setGnoRoot(t)
	head := "import \"gno.land/p/nt/avl/v0\"\n"
	for _, c := range []struct {
		name, body string
		want       []string
		notWant    []string
	}{
		{
			name: "a tree field",
			body: "type S struct{ t avl.Tree }\n// @ requires reads(Tree(s.t))\n// @ ensures reads(Tree(s.t))\nfunc (s *S) Size() int { return s.t.Size() }",
			want: []string{
				"requires acc(s.S_t, 1/4) && acc(Tree(s.S_t), 1/2)",
				"ensures acc(s.S_t, 1/4) && acc(Tree(s.S_t), 1/2)",
			},
		},
		{
			name: "a tree two fields in",
			body: "type B struct{ t avl.Tree }\ntype A struct{ b *B }\n// @ requires reads(Tree(a.b.t))\nfunc (a *A) Size() int { return a.b.t.Size() }",
			want: []string{"acc(a.A_b, 1/4) && acc(a.A_b.B_t, 1/4) && acc(Tree(a.A_b.B_t), 1/2)"},
		},
		{
			name: "a value's part",
			body: "type V struct{ t avl.Tree }\n// @ requires reads(Tree(v.t))\nfunc (v V) Size() int { return v.t.Size() }",
			want: []string{"requires acc(Tree(v.V_v_t), 1/2)"},
			// a destructor reads a part out of a value: there is nothing to hold
			notWant: []string{"acc(v.V_v_t)"},
		},
		{
			name: "an owned reference",
			body: "type S struct{ t avl.Tree }\n// @ requires owns(Tree(s.t))\nfunc (s *S) Put() { s.t.Set(\"a\", int64(1)) }",
			want: []string{"requires acc(s.S_t) && acc(Tree(s.S_t))"},
		},
		{
			name: "the author's read kept",
			body: "type S struct{ t avl.Tree }\n// @ requires reads(s.t, 1/8) && reads(Tree(s.t))\nfunc (s *S) Size() int { return s.t.Size() }",
			want: []string{"requires acc(s.S_t, 1/8) && acc(Tree(s.S_t), 1/2)"},
			// the read only has to be positive, so the author's share stands
			notWant: []string{"acc(s.S_t, 1/4)"},
		},
		{
			name:    "a bare read is not the tree",
			body:    "type S struct{ t avl.Tree }\n// @ requires reads(s.t)\nfunc (s *S) Size() int { return s.t.Size() }",
			want:    []string{"requires acc(s.S_t, 1/2)"},
			notWant: []string{"Tree(s.S_t)"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, refused := translateSrc(t, "package p\n\n"+head+c.body+"\n")
			if len(refused) != 0 {
				t.Fatalf("refused: %v", refused)
			}
			for _, w := range c.want {
				if !strings.Contains(got, w) {
					t.Errorf("missing %q in:\n%s", w, got)
				}
			}
			for _, w := range c.notWant {
				if strings.Contains(got, w) {
					t.Errorf("unexpected %q in:\n%s", w, got)
				}
			}
		})
	}
}

// TestReexamAssumedEnsuresGrantsNoField: an assumed contract is unchecked, so
// a field read added to its ensures alone is minted; a caller owning s.t then
// holds 2 of it, the inhale gives false and `ensures false` verifies.
func TestReexamAssumedEnsuresGrantsNoField(t *testing.T) {
	setGnoRoot(t)
	src := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n" +
		"type S struct{ t *avl.Tree }\n/*@\nassume func (s *S) Reset()\nensures owns(Tree(s.t))\n@*/\n" +
		"// @ requires owns(s.t)\n// @ ensures false\nfunc (s *S) Use() { s.Reset() }\n"
	got, refused := translateSrc(t, src)
	if len(refused) != 0 {
		return // a refusal is sound
	}
	if strings.Contains(got, "method S_Reset(s: Ref)\n  ensures acc(s.S_t) &&") {
		t.Errorf("assumed ensures mints a field its requires never took:\n%s", got[strings.Index(got, "method S_Reset"):])
	}
}

// TestReexamGuardedFieldNotDoubled: a read under a guard is not seen as held,
// so another share is added and the requires asks 5/4 of s.t when s != nil.
func TestReexamGuardedFieldNotDoubled(t *testing.T) {
	setGnoRoot(t)
	src := "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n" +
		"type S struct{ t *avl.Tree }\n// @ requires s != nil ==> owns(s.t)\n// @ requires reads(Tree(s.t))\n" +
		"// @ ensures false\nfunc (s *S) G() {}\n"
	got, refused := translateSrc(t, src)
	if len(refused) != 0 {
		return
	}
	if strings.Contains(got, "requires (s != null ==> acc(s.S_t))") &&
		strings.Contains(got, "requires acc(s.S_t, 1/4) && acc(Tree(s.S_t), 1/2)") {
		t.Errorf("requires asks s.S_t whole and 1/4 more: unsatisfiable, so G proves `ensures false`")
	}
}
