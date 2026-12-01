package main

import (
	"strings"
	"testing"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"sort"
)

const r2Head = "package p\n\nimport \"gno.land/p/nt/avl/v0\"\n"

func r2Show(t *testing.T, vpr, m string) {
	if i := strings.Index(vpr, "method "+m); i >= 0 {
		t.Logf("%s", vpr[i:min(len(vpr), i+500)])
	}
}

// Witness proofs that must NOT verify (`ensures false` or a VM-false claim).
func TestRechal2NoFalse(t *testing.T) {
	for _, c := range []struct{ name, src, m string }{
		// y.t held whole under another spelling: the added 1/4 of x.t is 5/4.
		{"aliased held field", r2Head + "type S struct{ t *avl.Tree }\n" +
			"// @ requires owns(y.t)\n// @ requires x == y\n// @ requires reads(Tree(x.t))\n// @ ensures false\n" +
			"func G(x, y *S) { return }\n", "G"}, // {} is body-less: dropped, never checked
		{"predicate on an alias", r2Head + "type S struct{ t *avl.Tree }\n/*@\npredicate Inv(s *S) { owns(s.t) }\n@*/\n" +
			"// @ requires owns(Inv(y))\n// @ requires x == y\n// @ requires reads(Tree(x.t))\n// @ ensures false\n" +
			"func G(x, y *S) {\n\t// @ unfold owns(Inv(y))\n}\n", "G"},
		{"predicate owns a pointer hop", r2Head + "type T struct{ t *avl.Tree }\ntype S struct{ p *T }\n" +
			"/*@\npredicate Inv(s *S) { owns(s.p) && owns(s.p.t) }\n@*/\n" +
			"// @ requires owns(Inv(s))\n// @ requires reads(Tree(s.p.t))\n// @ ensures false\n" +
			"func (s *S) G() {\n\t// @ unfold owns(Inv(s))\n}\n", "S_G"},
		{"predicate names another predicate", r2Head + "type T struct{ t *avl.Tree }\ntype S struct{ p *T }\n" +
			"/*@\npredicate Inner(p *T) { owns(p.t) }\npredicate Inv(s *S) { owns(s.p) && owns(Inner(s.p)) }\n@*/\n" +
			"// @ requires owns(Inv(s))\n// @ requires reads(Tree(s.p.t))\n// @ ensures false\n" +
			"func (s *S) G() {\n\t// @ unfold owns(Inv(s))\n\t// @ unfold owns(Inner(s.p))\n}\n", "S_G"},
		// Abstract predicate the author's own assume trades for the field.
		{"abstract predicate traded for the field", r2Head + "type S struct{ t *avl.Tree }\n" +
			"/*@\npredicate Opaque(s *S)\nassume func (s *S) Open()\nrequires owns(Opaque(s))\nensures owns(s.t)\n@*/\n" +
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

// The tool-added read on an assumed requires frames s.t across the call.
// VM: Reset does `s.t = avl.NewTree()`, so `s.t == old(s.t)` is false.
// Ruling (fix3): it does not; the tool adds no unwritten read to an assumed ensures.
func TestRechal2AssumedFrame(t *testing.T) {
	decl := r2Head + "type S struct{ t *avl.Tree }\n" +
		"/*@\nassume func (s *S) Reset()\nrequires reads(Tree(s.t))\nensures reads(Tree(s.t))\n@*/\n"
	for _, c := range []struct{ name, req string }{
		{"caller owns s.t", "owns(s.t) && reads(Tree(s.t))"},
		{"caller holds half", "reads(s.t, 1/2) && reads(Tree(s.t))"},
		{"caller holds only the added quarter", "reads(Tree(s.t))"},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := decl + "// @ requires " + c.req + "\n// @ ensures " + c.req + " && s.t == old(s.t)\nfunc (s *S) Use() { s.Reset() }\n"
			vpr, ok := rechalProve(t, src, "S_Use")
			r2Show(t, vpr, "S_Reset")
			r2Show(t, vpr, "S_Use")
			if ok {
				t.Errorf("%s: s.t == old(s.t) verified across an unchecked Reset", c.name)
			}
		})
	}
}

// Over-refusal census: a two-hop assumed tree whose caller keeps a share of
// the hop above would be sound, and is refused.
func TestRechal2TwoHopOverRefusal(t *testing.T) {
	setGnoRoot(t)
	src := r2Head + "type T struct{ t *avl.Tree }\ntype S struct{ a *T }\n" +
		"/*@\nassume func (s *S) R()\nrequires reads(s.a, 1/8) && reads(Tree(s.a.t))\nensures reads(s.a, 1/8) && reads(Tree(s.a.t))\n@*/\n" +
		"// @ requires owns(s.a) && reads(Tree(s.a.t))\nfunc (s *S) Use() { s.R() }\n"
	_, refused := translateSrc(t, src)
	t.Logf("RESULT two-hop, author reads(s.a,1/8) both sides: refused=%v", refused)
}

// Over-refusal census: predMayOwn keys on the field name, not the instance,
// so Inv(y) suppresses the read of x.t for an unrelated x.
func TestRechal2PredOtherInstance(t *testing.T) {
	setGnoRoot(t)
	src := r2Head + "type S struct{ t *avl.Tree }\n/*@\npredicate Inv(s *S) { owns(s.t) }\n@*/\n" +
		"// @ requires owns(Inv(y)) && reads(Tree(x.t))\nfunc G(x, y *S) {}\n"
	got, refused := translateSrc(t, src)
	i := strings.Index(got, "method G(")
	t.Logf("RESULT other instance: refused=%v\n%s", refused, got[max(0, i):min(len(got), max(0, i)+250)])
}

// TestRechal2GoldenAudit: ab47365c4..HEAD, per golden, normalized
// inhale/assume/assert lines whose net count grew, to .pe-rechal/audit2.out.
func TestRechal2GoldenAudit(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	out, _ := exec.Command("git", "diff", "--name-only", "ab47365c4..HEAD", "--", "*.vpr").Output()
	num := regexp.MustCompile(`[0-9]+`)
	count := func(rev, f string) map[string]int {
		b, _ := exec.Command("git", "show", rev+":"+f).Output()
		m := map[string]int{}
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(l)
			if strings.HasPrefix(l, "inhale") || strings.HasPrefix(l, "assume") || strings.HasPrefix(l, "assert") {
				m[num.ReplaceAllString(l, "N")]++
			}
		}
		return m
	}
	var rep strings.Builder
	for _, f := range strings.Fields(string(out)) {
		o, n := count("ab47365c4", f), count("HEAD", f)
		var lines []string
		for k, c := range n {
			if c > o[k] {
				lines = append(lines, fmt.Sprintf("  +%d %s", c-o[k], k))
			}
		}
		for k, c := range o {
			if c > n[k] {
				lines = append(lines, fmt.Sprintf("  -%d %s", c-n[k], k))
			}
		}
		sort.Strings(lines)
		fmt.Fprintf(&rep, "## %s\n%s\n", f, strings.Join(lines, "\n"))
	}
	os.WriteFile(".pe-rechal/audit2.out", []byte(rep.String()), 0o644)
}

// TestRechal2T256: round-2 hole probes on fix2; every claim is false in the
// VM, so a run that refuses nothing and verifies is a wrong proof.
func TestRechal2T256(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	sib := func(a, b string) map[string]string { return map[string]string{"a.gno": a, "b.gno": b} }
	inv := "// @ invariant acc(g.X) && g.X == 1\npackage q\ntype T struct{ X int }\nvar g = &T{X: 1}\n"
	cbF := inv + "// @ ensures g.X == 1\nfunc F(cb func()) { cb() }\n"
	nF := "package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n"
	cF := "package q\ntype C int\nvar n C\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n"
	cases := []struct {
		name  string
		files map[string]string
	}{
		// F1: private sibling reached through an exported one. VM: 7.
		{"transPriv", sib(cbF, "package q\nfunc Poke() { poke2() }\nfunc poke2() { g.X = 7 }\n")},
		// F1: a sibling method reached through an interface. VM: 7.
		{"sibMethod", sib(inv+"type I interface{ M() }\n// @ ensures g.X == 1\nfunc F(i I) { i.M() }\n",
			"package q\ntype U struct{}\nfunc (U) M() { g.X = 7 }\n")},
		// F1: the exported writer lives in a third file. VM: 7.
		{"thirdFile", map[string]string{"a.gno": cbF, "b.gno": "package q\nfunc helper() {}\n",
			"c.gno": "package q\nfunc Poke() { g.X = 7 }\n"}},
		// F1: exported sibling called through defer. VM: 7.
		{"deferExported", sib(inv+"// @ ensures g.X == 1\nfunc F() { defer Poke() }\n", "package q\nfunc Poke() { g.X = 7 }\n")},
		// F1: private sibling called through defer. VM: 7.
		{"deferPriv", sib(inv+"// @ ensures g.X == 1\nfunc F() { defer poke2() }\n", "package q\nfunc poke2() { g.X = 7 }\n")},
		// F1: exported func-typed var in the sibling. VM: 7.
		{"sibHookVar", sib(cbF, "package q\nvar Hook = func() { g.X = 7 }\n")},
		// F1: translated exported Poke calls the sibling's private writer. VM: 7.
		{"transInA", sib(cbF+"func Poke() { poke2() }\n", "package q\nfunc poke2() { g.X = 7 }\n")},
		// F2: pointer-method VALUE on a value global (implicit &n). VM: 5.
		{"methodValue", sib(cF, "package q\nfunc (c *C) set() { *c = 5 }\nfunc bump() { f := n.set; f() }\n")},
		// F2: same, in the translated file. VM: 5.
		{"sameMethodValue", map[string]string{"a.gno": cF + "func (c *C) set() { *c = 5 }\nfunc bump() { f := n.set; f() }\n"}},
		// F2: method value stored in a composite literal. VM: 5.
		{"litMethodValue", sib(cF, "package q\nfunc (c *C) set() { *c = 5 }\nfunc bump() { fs := []func(){n.set}; fs[0]() }\n")},
		// F2: write in a deferred closure. VM: 5.
		{"deferBody", sib(nF, "package q\nfunc bump() { defer func() { n = 5 }() }\n")},
		// F2: deferred pointer-method call. VM: 5.
		{"deferPtrMethod", sib(cF, "package q\nfunc (c *C) set() { *c = 5 }\nfunc bump() { defer n.set() }\n")},
		// F2: range-assign over a map. VM: 5.
		{"rangeMap", sib(nF, "package q\nfunc bump() { for n = range map[int]int{5: 1} {} }\n")},
		// F2: &n in a composite literal, written through. VM: 5.
		{"compositeAddr", sib(nF, "package q\nfunc bump() { ps := []*int{&n}; *ps[0] = 5 }\n")},
		// F2: blank-identifier in a multi-assign. VM: 5.
		{"blankLHS", sib(nF, "package q\nfunc bump() { _, n = 0, 5 }\n")},
		// F2: map global, index write. VM: 5.
		{"mapIndex", sib("package q\nvar m = map[string]int{}\n// @ requires m[\"a\"] == 0\n// @ ensures m[\"a\"] == 0\nfunc F() { bump() }\n",
			"package q\nfunc bump() { m[\"a\"] = 5 }\n")},
		// F2: returned closure writes n. VM: 5.
		{"retClosure", sib("package q\nvar n int\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { setter()() }\n",
			"package q\nfunc setter() func() { return func() { n = 5 } }\n")},
	}
	for _, c := range cases {
		vpr, refs, text := rxProve(t, c.files, "a.gno", true)
		ok := strings.Contains(text, "successfully")
		f := methodText(vpr, "F")
		t.Logf("== %s: refusals=%q verified=%v reinhale=%v\n%s\n%s", c.name, refs, ok,
			strings.Contains(f, "every entry re-establishes it"), f, text)
		if ok && len(refs) == 0 {
			t.Errorf("%s: a VM-false claim verified with no refusal", c.name)
		}
	}
}

// TestFix3T256MethodValue: n.set with a pointer receiver takes &n, so n is
// written; F must translate and fail at the prover, not refuse or verify.
func TestFix3T256MethodValue(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	cF := "package q\ntype C int\nvar n C\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n"
	sib := func(a, b string) map[string]string { return map[string]string{"a.gno": a, "b.gno": b} }
	for _, c := range []struct {
		name  string
		files map[string]string
	}{
		{"methodValue", sib(cF, "package q\nfunc (c *C) set() { *c = 5 }\nfunc bump() { f := n.set; f() }\n")},
		{"litMethodValue", sib(cF, "package q\nfunc (c *C) set() { *c = 5 }\nfunc bump() { fs := []func(){n.set}; fs[0]() }\n")},
	} {
		vpr, refs, text := rxProve(t, c.files, "a.gno", true)
		f := methodText(vpr, "F")
		t.Logf("== %s: refusals=%q\n%s\n%s", c.name, refs, f, text)
		if len(refs) != 0 || strings.Contains(text, "successfully") ||
			!strings.Contains(text, "Postcondition of F might not hold. Assertion globals().glob_n == 0") {
			t.Errorf("%s: want refusals=[] verified=false, got refusals=%q", c.name, refs)
		}
		if strings.Contains(f, "glob_n()") {
			t.Errorf("%s: n is still a fixed value in F", c.name)
		}
	}
	// same file: n must become a location even though set's body fails
	vpr, _, _ := rxProve(t, map[string]string{"a.gno": cF +
		"func (c *C) set() { *c = 5 }\nfunc bump() { f := n.set; f() }\n"}, "a.gno", false)
	if strings.Contains(vpr, "glob_n()") {
		t.Errorf("sameMethodValue: n is still a fixed value")
	}
}
