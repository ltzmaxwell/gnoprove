package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const r3Head = "package p\n\nimport \"gno.land/p/nt/avl/v0\"\ntype S struct{ t *avl.Tree }\ntype T struct{ t *avl.Tree }\ntype P struct{ p *T }\n"

// Must NOT verify. VM: R does `x.t = avl.NewTree()`, so x.t == old(x.t) is false.
// The author reads y.t, a sibling of the same type: held keyed on S_t
// suppresses both the requires read and the ensures drift for x.t.
func TestRechal3NoFalse(t *testing.T) {
	for _, c := range []struct{ name, src, m string }{
		{"sibling same-name field hides the assumed drift", r3Head +
			"/*@\nassume func R(x *S, y *S)\nrequires reads(y.t, 1/8) && reads(Tree(x.t))\nensures reads(y.t, 1/8) && reads(Tree(x.t))\n@*/\n" +
			"// @ requires owns(x.t) && reads(Tree(x.t)) && owns(y.t)\n// @ ensures owns(x.t) && x.t == old(x.t)\n" +
			"func Use(x, y *S) { R(x, y) }\n", "Use"},
		{"receiver and param, assumed", r3Head +
			"/*@\nassume func (s *S) R(o *S)\nrequires reads(o.t, 1/8) && reads(Tree(s.t))\nensures reads(o.t, 1/8) && reads(Tree(s.t))\n@*/\n" +
			"// @ requires owns(s.t) && reads(Tree(s.t)) && owns(o.t)\n// @ ensures owns(s.t) && s.t == old(s.t)\n" +
			"func (s *S) Use(o *S) { s.R(o) }\n", "S_Use"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Per method (logged) and per file (asserted: what the CLI and
			// certificates print as `verified`).
			vpr, ok := rechalProve(t, c.src, c.m)
			r2Show(t, vpr, "R")
			r2Show(t, vpr, "S_R")
			r2Show(t, vpr, c.m)
			t.Logf("RESULT %s: per-method verified=%v", c.m, ok)
			if !ok {
				return
			}
			requireProver(t)
			vp := filepath.Join(t.TempDir(), "p.vpr")
			if err := os.WriteFile(vp, []byte(vpr), 0o644); err != nil {
				t.Fatal(err)
			}
			if res := backendRun(vp, ""); strings.Contains(res.text, "successfully") {
				t.Errorf("%s: the file verifies a VM-false claim", c.m)
			}
		})
	}
}

// Must verify: single-receiver CHECKED tree reads keep their field read.
func TestRechal3CheckedSingleReceiver(t *testing.T) {
	for _, c := range []struct{ name, src, m string }{
		{"function param", r3Head + "// @ requires reads(Tree(a.t))\n// @ ensures reads(Tree(a.t))\nfunc G(a *S) int { return a.t.Size() }\n", "G"},
		{"method receiver", r3Head + "// @ requires reads(Tree(s.t))\n// @ ensures reads(Tree(s.t))\nfunc (s *S) G() int { return s.t.Size() }\n", "S_G"},
		{"other param of same type, unmentioned", r3Head + "// @ requires reads(Tree(s.t))\nfunc (s *S) G(o *S) int { return s.t.Size() }\n", "S_G"},
		{"other type, same field name", r3Head + "// @ requires reads(Tree(s.t)) && reads(Tree(u.t))\nfunc G(s *S, u *T) int { return s.t.Size() + u.t.Size() }\n", "G"},
		{"two hops", r3Head + "// @ requires reads(Tree(q.p.t))\nfunc G(q *P) int { return q.p.t.Size() }\n", "G"},
		{"owned field, owned tree", r3Head + "// @ requires owns(s.t) && owns(Tree(s.t))\n// @ ensures owns(s.t) && owns(Tree(s.t))\nfunc G(s *S) int { return s.t.Size() }\n", "G"},
	} {
		t.Run(c.name, func(t *testing.T) {
			vpr, ok := rechalProve(t, c.src, c.m)
			r2Show(t, vpr, c.m)
			if !ok {
				t.Errorf("%s: single-receiver checked tree read not verified", c.m)
			}
		})
	}
}

// TestRechal3T256: round-3 probes on fix3 (method values, call forms); every
// claim is false in the VM, so a run that refuses nothing and verifies is wrong.
func TestRechal3T256(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	sib := func(a, b string) map[string]string { return map[string]string{"a.gno": a, "b.gno": b} }
	cF := "package q\ntype C int\nvar n C\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n"
	set := "package q\nfunc (c *C) set() { *c = 5 }\n"
	cases := []struct {
		name  string
		files map[string]string
	}{
		// method value through a typed var decl. VM: 5.
		{"varMethodValue", sib(cF, set+"func bump() { var f func() = n.set; f() }\n")},
		// call through parens. VM: 5.
		{"parenCall", sib(cF, set+"func bump() { (n.set)() }\n")},
		// method value passed as an argument. VM: 5.
		{"argMethodValue", sib(cF, set+"func call(f func()) { f() }\nfunc bump() { call(n.set) }\n")},
		// method value returned from a sibling function. VM: 5.
		{"retMethodValue", sib(cF, set+"func get() func() { return n.set }\nfunc bump() { get()() }\n")},
		// method value in a map literal. VM: 5.
		{"mapMethodValue", sib(cF, set+"func bump() { m := map[int]func(){1: n.set}; m[1]() }\n")},
		// call on an explicit pointer global aliasing n (declared in a.gno). VM: 5.
		{"ptrCall", sib("package q\ntype C int\nvar n C\nvar pn = &n\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
			set+"func bump() { pn.set() }\n")},
		// method value on an explicit pointer global aliasing n. VM: 5.
		{"ptrMethodValue", sib("package q\ntype C int\nvar n C\nvar pn = &n\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n",
			set+"func bump() { f := pn.set; f() }\n")},
		// method value on a struct global's field. VM: 5.
		{"fieldMethodValue", sib("package q\ntype C int\ntype S struct{ n C }\nvar s S\n// @ requires acc(s.n) && s.n == 0\n// @ ensures acc(s.n) && s.n == 0\nfunc F() { bump() }\n",
			set+"func bump() { f := s.n.set; f() }\n")},
		// promoted method value through an embedded field. VM: 5.
		{"embedMethodValue", sib("package q\ntype C int\ntype S struct{ C }\nvar s S\n// @ requires acc(s.C) && s.C == 0\n// @ ensures acc(s.C) && s.C == 0\nfunc F() { bump() }\n",
			set+"func bump() { f := s.set; f() }\n")},
		// method value through an interface holding &n. VM: 5.
		{"ifaceMethodValue", sib(cF, set+"type I interface{ set() }\nfunc bump() { var i I = &n; f := i.set; f() }\n")},
		// method value on an array global's element. VM: 5.
		{"arrMethodValue", sib("package q\ntype C int\nvar a [2]C\n// @ requires a[0] == 0\n// @ ensures a[0] == 0\nfunc F() { bump() }\n",
			set+"func bump() { f := a[0].set; f() }\n")},
		// same, with a contract whose no-write control verifies. VM: 5.
		{"arrMethodValue2", sib("package q\ntype C int\nvar a [2]C\n// @ requires len(a) == 2 && a[0] == 0\n// @ ensures len(a) == 2 && a[0] == 0\nfunc F() { bump() }\n",
			set+"func bump() { f := a[0].set; f() }\n")},
		// array element, call form. VM: 5.
		{"arrCall2", sib("package q\ntype C int\nvar a [2]C\n// @ requires len(a) == 2 && a[0] == 0\n// @ ensures len(a) == 2 && a[0] == 0\nfunc F() { bump() }\n",
			set+"func bump() { a[0].set() }\n")},
		// same file, call through parens. VM: 5.
		{"sameParenCall", map[string]string{"a.gno": cF + "func (c *C) set() { *c = 5 }\nfunc bump() { (n.set)() }\n"}},
		// same file, method value as an argument. VM: 5.
		{"sameArgMethodValue", map[string]string{"a.gno": cF + "func (c *C) set() { *c = 5 }\nfunc call(f func()) { f() }\nfunc bump() { call(n.set) }\n"}},
	}
	for _, c := range cases {
		vpr, refs, text := rxProve(t, c.files, "a.gno", true)
		ok := strings.Contains(text, "successfully")
		f := methodText(vpr, "F")
		t.Logf("== %s: refusals=%q verified=%v fixedN=%v reinhale=%v\n%s\n%s", c.name, refs, ok,
			strings.Contains(vpr, "glob_n()"), strings.Contains(f, "every entry re-establishes it"), f, text)
		if ok && len(refs) == 0 {
			t.Errorf("%s: a VM-false claim verified with no refusal", c.name)
		}
	}
}

// TestRechal3Controls: the same contracts with a sibling that writes nothing;
// one that also fails cannot tell a seen write from an unrelated error.
func TestRechal3Controls(t *testing.T) {
	if _, err := os.Stat(".pe-rechal/on"); err != nil {
		t.Skip("gate file absent")
	}
	sib := func(a, b string) map[string]string { return map[string]string{"a.gno": a, "b.gno": b} }
	set := "package q\nfunc (c *C) set() { *c = 5 }\nfunc bump() {}\n"
	for _, c := range []struct{ name, a string }{
		{"ptrCtl", "package q\ntype C int\nvar n C\nvar pn = &n\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n"},
		{"fieldCtl", "package q\ntype C int\ntype S struct{ n C }\nvar s S\n// @ requires acc(s.n) && s.n == 0\n// @ ensures acc(s.n) && s.n == 0\nfunc F() { bump() }\n"},
		{"arrCtl", "package q\ntype C int\nvar a [2]C\n// @ requires a[0] == 0\n// @ ensures a[0] == 0\nfunc F() { bump() }\n"},
		{"fieldCtl2", "package q\ntype C int\ntype S struct{ n C }\nvar s S\n// @ requires s.n == 0\n// @ ensures s.n == 0\nfunc F() { bump() }\n"},
		{"fieldCtl3", "package q\ntype C int\ntype S struct{ n C }\nvar s = &S{}\n// @ requires acc(s.n) && s.n == 0\n// @ ensures acc(s.n) && s.n == 0\nfunc F() { bump() }\n"},
		{"arrCtl2", "package q\ntype C int\nvar a [2]C\n// @ requires len(a) == 2 && a[0] == 0\n// @ ensures len(a) == 2 && a[0] == 0\nfunc F() { bump() }\n"},
		{"ptrCtl2", "package q\ntype C int\nvar pn = new(C)\n// @ requires acc(*pn) && *pn == 0\n// @ ensures acc(*pn) && *pn == 0\nfunc F() { bump() }\n"},
		{"cellCtl", "package q\ntype C int\nvar n C\n// @ requires n == 0\n// @ ensures n == 0\nfunc F() { bump() }\n"},
	} {
		_, refs, text := rxProve(t, sib(c.a, set), "a.gno", true)
		t.Logf("== %s: refusals=%q verified=%v\n%s", c.name, refs, strings.Contains(text, "successfully"), text)
	}
}
