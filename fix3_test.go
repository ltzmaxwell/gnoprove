package main

import (
	"strings"
	"testing"
)

const fix3Head = "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n"

// Attacks on fix3: none of these may prove `ensures false`.
func TestFix3NoFalse(t *testing.T) {
	for _, c := range []struct{ name, src, m string }{
		// receiver and parameter spell one field two ways
		{"receiver alias", fix3Head + "type S struct{ t *avl.Tree }\n" +
			"// @ requires reads(Tree(s.t))\n// @ requires s == o\n// @ requires owns(o.t)\n// @ ensures false\n" +
			"func (s *S) G(o *S) { return }\n", "S_G"},
		// a checked (failing) Open trades the body-less predicate for s.t
		{"declared contract trades an abstract predicate", fix3Head + "type S struct{ t *avl.Tree }\n" +
			"/*@\npredicate Opaque(s *S)\n@*/\n" +
			"// @ requires owns(Opaque(s))\n// @ ensures owns(s.t)\nfunc (s *S) Open() {}\n" +
			"// @ requires owns(Opaque(s))\n// @ requires reads(Tree(s.t))\n// @ ensures false\n" +
			"func (s *S) G() { s.Open() }\n", "S_G"},
	} {
		t.Run(c.name, func(t *testing.T) {
			vpr, ok := rechalProve(t, c.src, c.m)
			r2Show(t, vpr, c.m)
			if ok {
				t.Errorf("%s proves a false claim", c.m)
			}
		})
	}
}

// The author's own read in an assumed ensures is the escape hatch: accepted,
// and the caller's frame is the author's premise, not the tool's.
func TestFix3AssumedAuthorReadAccepted(t *testing.T) {
	setGnoRoot(t)
	src := fix3Head + "type S struct{ t *avl.Tree }\n" +
		"/*@\nassume func (s *S) R()\nrequires reads(s.t, 1/8) && reads(Tree(s.t))\nensures reads(s.t, 1/8) && reads(Tree(s.t))\n@*/\n" +
		"// @ requires owns(s.t) && reads(Tree(s.t))\nfunc (s *S) Use() { s.R() }\n"
	got, refused := translateSrc(t, src)
	if len(refused) != 0 {
		t.Fatalf("refused: %v", refused)
	}
	i := strings.Index(got, "method S_R")
	if sec := got[i:min(len(got), i+300)]; !strings.Contains(sec, "ensures acc(s.S_t, 1/8) && acc(Tree(s.S_t), 1/2)") {
		t.Errorf("author's ensures read not kept as written:\n%s", sec)
	}
}

// Census (logged): two receivers, one field name, no alias. held is keyed on
// the field, so b.t gets no read and the contract is ill-formed: over-refusal.
func TestFix3TwoReceiversOverRefusal(t *testing.T) {
	src := fix3Head + "type S struct{ t *avl.Tree }\n" +
		"// @ requires reads(Tree(a.t)) && reads(Tree(b.t))\nfunc G(a, b *S) int { return a.t.Size() + b.t.Size() }\n"
	vpr, ok := rechalProve(t, src, "G")
	r2Show(t, vpr, "G")
	t.Logf("RESULT two receivers a.t, b.t: verified=%v", ok)
}
