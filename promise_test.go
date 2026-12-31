package main

import (
	"go/types"
	"maps"
	"slices"
	"strings"
	"testing"
)

// TestReadPromise: what a promise names, selects and binds, however spelled.
func TestReadPromise(t *testing.T) {
	for _, c := range []struct {
		src, names, fields, bound string
		unread                    bool
	}{
		{src: "(*box).N == x . M", names: "box x", fields: "M N"},
		{src: `g("a.b") == s`, names: "g s"},
		{src: "a ==> (forall i int :: {t[i]} 0 <= i ==> t[i].n > lo)", names: "a implies int lo t", fields: "n", bound: "i"},
		{src: "forall k int :: v.k == k", names: "v", fields: "k", bound: "k"},
		{src: "unfolding P(q) in q.n > 0", names: "P q", fields: "n"},
		{src: "for each b in c.d: b > 0", names: "b c d each for in", fields: "b c d each for in", unread: true},
	} {
		p := readPromise(c.src)
		for _, k := range []struct {
			what string
			got  map[string]bool
			want string
		}{{"names", p.names, c.names}, {"fields", p.fields, c.fields}, {"bound", p.bound, c.bound}} {
			delete(k.got, "implies") // how ==> is read
			got := strings.Join(slices.Sorted(maps.Keys(k.got)), " ")
			if want := strings.ReplaceAll(strings.ReplaceAll(k.want, "implies ", ""), "int ", ""); got != want {
				t.Errorf("%s: %s = %q, want %q", c.src, k.what, got, want)
			}
		}
		if p.read == c.unread {
			t.Errorf("%s: read = %v", c.src, p.read)
		}
	}
}

// TestRenamedPromise: a renamed name is never caught by a quantifier.
func TestRenamedPromise(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"x.n > 0 && y.x == x", "r.n > 0 && y.x == r"},
		{"(forall r int :: r < x.n)", "(forall r_b int :: r_b < r.n)"},
		{"x.n == r.n", ""},
	} {
		got, ok := readPromise(c.src).renamed("x", "r")
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: %q, %v, want %q", c.src, got, ok, c.want)
		}
	}
}

// TestTickets: one ticket reads the same in every spelling.
func TestTickets(t *testing.T) {
	for src, want := range map[string]ticket{
		"owns(a.n)":                     {root: "a", path: ".n", full: true},
		"reads((*a) . n)":               {root: "a", path: ".n"},
		"b ==> acc((a).n.m, 1/2)":       {root: "a", path: ".n.m"},
		"acc(a.n, (write))":             {root: "a", path: ".n", full: true},
		"acc(Tree(a.t))":                {pred: "Tree", root: "a", path: ".t", full: true},
		"Owned(a) && a.n > len(b)":      {pred: "Owned", root: "a", full: true},
		"owns(a.list[3])":               {root: "a", path: ".list[]", full: true},
		"(forall i int :: acc(a.l[i]))": {root: "a", path: ".l[]", full: true},
	} {
		got := tickets(src)
		if len(got) != 1 {
			t.Errorf("%s: %d tickets", src, len(got))
			continue
		}
		if got[0].text = ""; got[0] != want {
			t.Errorf("%s: %+v, want %+v", src, got[0], want)
		}
	}
}

func TestSelectors(t *testing.T) {
	st := types.NewStruct([]*types.Var{types.NewField(0, nil, "n", types.Typ[types.Int], false)}, nil)
	for src, want := range map[string]string{
		"(*b).n > 0":                "b",
		"b . n > c.other":           "b",
		"(forall q T :: q.n > b.n)": "b",
		"for each v in b.n: v > 0":  "b",
		"b.n > c.n":                 "b c",
	} {
		if got := strings.Join(selectors(src, st), " "); got != want {
			t.Errorf("%s: %q, want %q", src, got, want)
		}
	}
}

// TestRuleOnHandedOutObject (FP-193): the object a rule is about is found in
// every spelling, and behind an embedded pointer.
func TestRuleOnHandedOutObject(t *testing.T) {
	const head = "package p\n\ntype In struct{ N int }\n\ntype Out struct{ *In }\n\n" +
		"var box = &In{}\n\nvar out = Out{In: box}\n\nvar held any = box\n\nvar all = []*In{box}\n\n" +
		"/*@\npredicate Zero(box Out) { Deep(box.In) }\n@*/\n\n/*@\npredicate Deep(p *In) { owns(p.N) && p.N == 0 }\n@*/\n\nfunc Give() *In { return box }\n\n"
	for _, rule := range []string{
		"view(all)[0].N == 0", "Zero(out)", "(forall i int :: 0 <= i && i < len(all) ==> all[i].N == 0)",
		"box.N == 0", "(*box).N == 0", "(box).N == 0", "box . N == 0", "out.In.N == 0", "out.N == 0", "held.(*In).N == 0",
	} {
		_, tr := translateSrcWithTranslator(t, head+"// @ invariant "+rule+"\n")
		if !slices.ContainsFunc(tr.clauseObjects(rule, nil), func(o clauseRead) bool {
			return slices.Contains(tr.pt.objectsAt(o.path), tr.pt.objectsAt("box")[0])
		}) {
			t.Errorf("%s: the object of box is not found: %v", rule, tr.clauseObjects(rule, nil))
		}
	}
}

// TestNopanicIfSpelling: a call in brackets is a call, a word in quotes is not.
func TestNopanicIfSpelling(t *testing.T) {
	for c, want := range map[string]string{
		"len(s) > 0": "", `s != "old(x)"`: "", "(old)(n) > 0": "old(...)", "result > 0": "a result",
		"res0 > 0": "a result", "res > 0": "", "owns(p.n)": "a permission (owns)",
		"(forall i int :: i > n)": "a quantifier", "f(runtime.CurrentRealm())": "a realm value",
	} {
		if got := npifForbids(c); got != want {
			t.Errorf("%s: %q, want %q", c, got, want)
		}
	}
}

// TestReadRule: a predicate's body is part of the rule that names it.
func TestReadRule(t *testing.T) {
	tr := &translator{predBodies: map[string]predText{
		"P": {formals: []string{"x"}, src: "x.n > lo && Q(x)"}, "Q": {formals: []string{"y"}, src: "P(y) || y.m"},
	}}
	p := tr.readRule("P(u)")
	if got := strings.Join(slices.Sorted(maps.Keys(p.fields)), " "); got != "m n" {
		t.Errorf("fields %q", got)
	}
	if !p.names["lo"] || p.names["x"] || p.names["y"] || !p.names["u"] {
		t.Errorf("names %v", p.names)
	}
}
