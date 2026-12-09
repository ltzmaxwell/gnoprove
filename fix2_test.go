package main

import (
	"strings"
	"testing"
)

const fix2Head = "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n"

// An assumed ensures never hands back a read below a parameter's own field:
// two and three hops refuse; only the author's own reads are kept.
func TestFix2AssumedDeepMirrorRefused(t *testing.T) {
	for _, c := range []struct{ name, types, path string }{
		{"two hops", "type T struct{ t *avl.Tree }\ntype S struct{ p *T }\n", "s.p.t"},
		{"three hops", "type U struct{ t *avl.Tree }\ntype T struct{ b *U }\ntype S struct{ p *T }\n", "s.p.b.t"},
	} {
		t.Run(c.name, func(t *testing.T) {
			setGnoRoot(t)
			src := fix2Head + c.types +
				"/*@\nassume func (s *S) R()\nrequires reads(Tree(" + c.path + "))\nensures reads(Tree(" + c.path + "))\n@*/\n" +
				"// @ requires reads(Tree(" + c.path + "))\nfunc (s *S) Use() { s.R() }\n"
			got, refused := translateSrc(t, src)
			if len(refused) == 0 || !strings.Contains(strings.Join(refused, "\n"), "assumed ensures names a tree below") {
				i := strings.Index(got, "method S_R")
				t.Errorf("deep assumed mirror not refused: %v\n%s", refused, got[max(0, i):min(len(got), max(0, i)+300)])
			}
		})
	}
	t.Run("a pure function's result is no parameter", func(t *testing.T) {
		setGnoRoot(t)
		src := fix2Head + "type T struct{ t *avl.Tree }\ntype S struct{ p *T }\n" +
			"/*@\nassume pure func get(s *S) *T\n  requires reads(s.p)\n  ensures result == s.p\n" +
			"assume func (s *S) R()\nrequires reads(s.p) && reads(Tree(get(s).t))\nensures reads(s.p) && reads(Tree(get(s).t))\n@*/\n" +
			"// @ requires reads(s.p) && reads(Tree(s.p.t))\nfunc (s *S) Use() { s.R() }\n"
		got, refused := translateSrc(t, src)
		i := strings.Index(got, "method S_R")
		if i >= 0 && len(refused) == 0 {
			sec := got[i:min(len(got), i+400)]
			if _, ens, _ := strings.Cut(sec, "ensures"); strings.Contains(ens, "acc(get(s).T_t") {
				t.Errorf("assumed ensures mirrors a read under a function's result:\n%s", sec)
			}
		}
		t.Logf("refused: %v", refused)
	})
	t.Run("an author-written read is the author's premise", func(t *testing.T) {
		setGnoRoot(t)
		src := fix2Head + "type T struct{ t *avl.Tree }\ntype S struct{ p *T }\n" +
			"/*@\nassume func (s *S) R()\nrequires reads(Tree(s.p.t))\nensures reads(s.p) && reads(s.p.t) && reads(Tree(s.p.t))\n@*/\n" +
			"// @ requires reads(Tree(s.p.t))\nfunc (s *S) Use() { s.R() }\n"
		if _, refused := translateSrc(t, src); len(refused) != 0 {
			t.Errorf("refused: %v", refused)
		}
	})
}

// A field a predicate in the clause set may hold, directly, nested, or
// through another predicate, gets no share on top; an unrelated one does.
func TestFix2PredicateHeldFields(t *testing.T) {
	for _, c := range []struct {
		name, decls, req, hop string
		want                  bool
	}{
		{"nested field", "type T struct{ t *avl.Tree }\ntype S struct{ a *T }\n/*@\npredicate Inv(s *S) { reads(s.a) && owns(s.a.t) }\n@*/\n",
			"owns(Inv(s)) && reads(s.a) && reads(Tree(s.a.t))", "acc(s.S_a.T_t, 1/4)", false},
		{"alias predicate", "type S struct{ t *avl.Tree }\n/*@\npredicate Inv(s *S) { owns(s.t) }\npredicate Inv2(s *S) { owns(Inv(s)) }\n@*/\n",
			"owns(Inv2(s)) && reads(Tree(s.t))", "acc(s.S_t, 1/4)", false},
		{"abstract predicate", "type S struct{ t *avl.Tree }\n/*@\npredicate Opaque(s *S)\n@*/\n",
			"owns(Opaque(s)) && reads(Tree(s.t))", "acc(s.S_t, 1/4)", false}, // an assume may trade it for s.t
		{"unrelated field","type S struct{ t *avl.Tree; u int }\n/*@\npredicate Q(s *S) { owns(s.u) }\n@*/\n",
			"owns(Q(s)) && reads(Tree(s.t))", "acc(s.S_t, 1/4)", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			setGnoRoot(t)
			src := fix2Head + c.decls + "// @ requires " + c.req + "\nfunc (s *S) G() {}\n"
			got, refused := translateSrc(t, src)
			if len(refused) != 0 {
				t.Fatalf("refused: %v", refused)
			}
			i := strings.Index(got, "method S_G")
			sec := got[i:min(len(got), i+400)]
			if strings.Contains(sec, c.hop) != c.want {
				t.Errorf("want %s present=%v:\n%s", c.hop, c.want, sec)
			}
		})
	}
}

// Backend: the alias and nested-field predicates cannot prove `ensures false`.
func TestFix2PredicateAliasNoFalse(t *testing.T) {
	src := fix2Head + "type S struct{ t *avl.Tree }\n/*@\npredicate Inv(s *S) { owns(s.t) }\npredicate Inv2(s *S) { owns(Inv(s)) }\n@*/\n" +
		"// @ requires owns(Inv2(s))\n// @ requires reads(Tree(s.t))\n// @ ensures false\n" +
		"func (s *S) G() {\n\t// @ unfold owns(Inv2(s))\n\t// @ unfold owns(Inv(s))\n}\n"
	if _, ok := rechalProve(t, src, "S_G"); ok {
		t.Errorf("S_G proves `ensures false` through an alias predicate")
	}
}
