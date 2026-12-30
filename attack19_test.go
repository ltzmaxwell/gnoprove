package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// round19 is one small program: refused holds the words of its refusal, ""
// where it must be taken; says the text its translation must hold.
type round19 struct{ name, src, refused, says string }

func (c round19) run(t *testing.T) *translator {
	t.Helper()
	vpr, tr := translateSrcWithTranslator(t, "package p\n\n"+c.src+"\n")
	got := strings.Join(tr.refusals(), "\n")
	if c.refused == "" && got != "" || !strings.Contains(got, c.refused) {
		t.Errorf("%s: refusals %q, want %q", c.name, got, c.refused)
	}
	if !strings.Contains(vpr, c.says) {
		t.Errorf("%s: no %q in\n%s", c.name, c.says, vpr)
	}
	return tr
}

const add19 = "// @ requires x >= 0\nfunc add(x int) int { return x }\n\n"

const sorted19 = "import \"sort\"\n\ntype S struct{ x, y []int }\n\nfunc F() { sort.Sort(S{x: []int{2, 1}}) }\n\n" +
	"func (s S) Len() int { return len(s.x) }\n\nfunc (s S) Swap(i, j int) { s.x[i], s.x[j] = s.x[j], s.x[i] }\n\n"

// TestRequiresIsAsked: a call that names its function checks what that
// requires, wherever it stands; one that cannot is refused.
func TestRequiresIsAsked(t *testing.T) {
	setGnoRoot(t)
	const value, start = "it is used as a value", "a package variable's first value calls add"
	const w = "type W interface{ Do(x int) }\n\ntype w struct{}\n\n"
	for _, c := range []round19{
		{"in a panic", add19 + "func F() { panic(add(-5)) }", "", ":= add(-5"},
		{"panic of a plain value", "func F(s string) { panic(\"no \" + s) }", "", "assume false // panic"},
		{"in a start value", add19 + "var y = add(-5)", start, ""},
		{"in a list of a start value", add19 + "var y = []int{add(-5)}", start, ""},
		{"a start value that owes nothing", "func two() int { return 2 }\n\nvar y = two()", "", ""},
		{"kept in a variable", add19 + "func F() int { f := add; return f(-5) }", value, ""},
		{"called by name", add19 + "func F() int { return add(5) }", "", ":= add(5"},
		{"through an interface", w + "// @ requires x >= 0\nfunc (w) Do(x int) {}\n\nfunc F() { var a W = w{}; a.Do(-5) }", "a.Do may run it", ""},
		{"run by package sort", sorted19 + "// @ requires i > j\nfunc (s S) Less(i, j int) bool { return s.x[i] < s.x[j] }", "data.Less may run it", ""},
		{"a place sort keeps", sorted19 + "// @ requires readsAll(s.x, 1/2) && 0 <= i && i < len(s.x) && j < len(s.x) && 0 <= j\nfunc (s S) Less(i, j int) bool { return s.x[i] < s.x[j] }", "", ""},
		{"a place of another list", sorted19 + "// @ requires 0 <= i && i < len(s.y)\nfunc (s S) Less(i, j int) bool { return s.y[i] < s.y[j] }", "data.Less may run it", ""},
		{"an interface method nothing here runs", "// @ requires x >= 0\nfunc (w) Do(x int) {}\n\ntype w struct{}\n\ntype W interface{ Do(x int) }", "", ""},
		{"an interface method that owes nothing", w + "func (w) Do(x int) {}\n\nfunc F() { var a W = w{}; a.Do(-5) }", "", ""},
	} {
		c.run(t)
	}
}

// TestLooseRules: a loop's rule belongs to the loop below it, and raw text
// never goes on with the line above.
func TestLooseRules(t *testing.T) {
	const loose, goesOn = "an invariant that stands above no loop", "would go on with the clause above it"
	for _, c := range []round19{
		{"below the loop", "func F(x int) int {\n\tfor i := 0; i < 9; i++ {\n\t}\n\t// @ invariant x == 1\n\treturn x\n}", loose, ""},
		{"above the loop", "func F(x int) int {\n\t// @ invariant 0 <= i\n\tfor i := 0; i < 9; i++ {\n\t}\n\treturn x\n}", "", "invariant 0 <= i"},
		{"raw above the loop", "func F(x int) int {\n\t// @raw invariant 0 <= i\n\tfor i := 0; i < 9; i++ {\n\t}\n\treturn x\n}", "", "invariant 0 <= i"},
		{"raw below a promise", "// @ ensures result == 1\n// @ raw || true\nfunc F(x int) int { return x }", goesOn, ""},
		{"raw if of its own", "func F(x int) int {\n\t// @raw if (x > 0) {\n\t// @raw assert x > 0 } // done\n\t// @raw assert true\n\treturn x\n}", "", "if (x > 0) {"},
		{"raw if that takes the next", "func F(x int) int {\n\t// @raw if (x > 0) { assert x > 0 } else\n\treturn x\n}", "without its own braces", ""},
		{"raw method below a promise", "// @ ensures result == 1\n// @ raw method zz(x: Int) returns (r: Int)\nfunc F(x int) int { return x }", goesOn, ""},
	} {
		c.run(t)
	}
}

// TestAnotherWalk: a loop over a map run again may list the keys in another order.
func TestAnotherWalk(t *testing.T) {
	const m = "// @ requires owns(m)\nfunc F(m map[int]int) int {\n\tn := 0\n\t// @ invariant owns(m)\n\tfor i := 0; i < 2; i++ {\n\t\t// @ invariant owns(m)\n\t\tfor k := range m {\n\t\t\tn += k\n\t\t}\n\t}\n\treturn n\n}"
	round19{"inside a loop", m, "", "_walk + 1"}.run(t)
	once := strings.NewReplacer("\t// @ invariant owns(m)\n\tfor i := 0; i < 2; i++ {\n\t", "\t{\n\t").Replace(m)
	if vpr, _ := translateSrc(t, "package p\n\n"+once+"\n"); strings.Contains(vpr, "_walk + 1") {
		t.Errorf("a loop run once takes another walk:\n%s", vpr)
	}
}

// TestKeyPutBack: a call in a walk is refused when it may reach the map; a
// library function given only text cannot.
func TestKeyPutBack(t *testing.T) {
	setGnoRoot(t)
	const walk = "func Drop(m map[string]int, k string) {\n\tdelete(m, k)\n\tm[k] = 1\n}\n\ntype K string\n\nfunc (k K) String() string { return \"\" }\n\n// @ requires owns(m)\nfunc F(m map[string]int) string {\n\ts := \"\"\n\t// @ invariant owns(m)\n\tfor k := range m {\n\t\tBODY\n\t}\n\treturn s\n}"
	const no = "changing a map while ranging over it"
	for body, refused := range map[string]bool{
		`s = strings.ToUpper(k)`:       false,
		`Drop(m, k)`:                   true,
		`s = ufmt.Sprintf("%s", K(k))`: true,
		`s = ufmt.Sprintf("%s", k)`:    false,
	} {
		_, tr := translateSrcWithTranslator(t, "package p\n\nimport (\n\t\"strings\"\n\n\t\"gno.land/p/nt/ufmt/v0\"\n)\n\nvar _, _ = strings.ToUpper, ufmt.Sprintf\n\n"+strings.Replace(walk, "BODY", body, 1)+"\n")
		if got := strings.Contains(strings.Join(tr.refusals(), "\n"), no); got != refused {
			t.Errorf("%s: refused %v: %q", body, got, tr.refusals())
		}
	}
}

// TestOwedInWords: a ticket on t.n says t is not nil, which an outside caller
// must be told unless the body panics on it; so must the objects a grant for
// each element keeps apart.
func TestOwedInWords(t *testing.T) {
	const T = "type T struct{ n int }\n\n// @ invariant total >= 0\nvar total int\n\n"
	for _, c := range []struct {
		round19
		told bool
	}{
		{round19{"asked first", T + "// @ requires owns(t.n)\nfunc Set(t *T) {\n\tif t == nil {\n\t\ttotal = 1\n\t}\n}", "", ""}, true},
		{round19{"read first", T + "// @ requires owns(t.n)\nfunc Set(t *T) { total = t.n * t.n }", "", ""}, false},
		{round19{"read first, and it promises to return", T + "// @ requires owns(t.n)\n// @ nopanic\nfunc Set(t *T) { t.n = 1 }", "", ""}, true},
	} {
		tr := c.run(t)
		got := slices.ContainsFunc(tr.factReqs["Set"], func(f ticketFact) bool { return !tr.panicsFirst(tr.declNamed("Set"), f) })
		if got != c.told {
			t.Errorf("%s: told %v, want %v: %v", c.name, got, c.told, tr.factReqs["Set"])
		}
	}
	each := round19{"a grant for each", "type P struct{ n int }\n\n// @ requires forall i int :: 0 <= i && i < len(ps) ==> reads(ps[i]) && owns(ps[i].n)\nfunc F(ps []*P) {}", "", ""}.run(t)
	if !slices.ContainsFunc(each.premises, func(p string) bool { return strings.HasPrefix(p, "separation: ps[i] is no other object granted n") }) {
		t.Errorf("the grant for each element tells of no separation: %q", each.premises)
	}
	if want := "for each i: 0 <= i && i < len(ps) ==> ps[i] != nil"; !slices.ContainsFunc(each.factReqs["F"], func(f ticketFact) bool { return f.text == want }) {
		t.Errorf("the grant for each element: %v, want %q", each.factReqs["F"], want)
	}
}

// TestOwedInEverySpelling: a ticket whose owner is spelled another way says as much.
func TestOwedInEverySpelling(t *testing.T) {
	const src = "type T struct {\n\tn int\n\tnext *T\n\tglob_p *T\n}\n\n// @ pure\nfunc id(t *T) *T { return t }\n\n/*@\npredicate P(t *T) { owns(t.next) && t.next != nil && owns(t.next.n) }\n@*/\n\n" +
		"// @ requires CLAUSE\nfunc F(t *T, ok bool, glob_t *T, s []int, ss [][]int, ts []*T) {}"
	for clause, want := range map[string]string{
		"owns((t).n)":                             "t != nil",
		"owns(((t)).n)":                           "t != nil",
		"owns(id(t).n)":                           "id(t) != nil",
		"owns(ite(ok, t, t).n)":                   "(ok ? t : t) != nil",
		"owns(glob_t.n)":                          "glob_t != nil",
		"owns(t.glob_p) && owns(t.glob_p.n)":      "t.glob_p != nil",
		"owns((s)[0])":                            "len(s) > 0",
		"owns(s[(0)])":                            "len(s) > 0",
		"owns(s[len(s) - 1])":                     "len(s) > len(s) - 1",
		"reads(ss[0]) && owns(ss[0][1])":          "len(ss[0]) > 1",
		"for each k, x in ts: owns(x.n)":          "for each k: 0 <= k && k < len(view(ts)) ==> view(ts)[k] != nil",
		"for each x in ts: x != nil && owns(x.n)": "",
	} {
		tr := round19{clause, strings.Replace(src, "CLAUSE", clause, 1), "", ""}.run(t)
		facts := tr.factReqs["F"]
		if want == "" && len(facts) > 0 || want != "" && !slices.ContainsFunc(facts, func(f ticketFact) bool { return f.text == want }) {
			t.Errorf("%s: %v, want %q", clause, facts, want)
		}
	}
}

// TestOctalPlaces: 010 is eight wherever a number may stand.
func TestOctalPlaces(t *testing.T) {
	round19{"index of a list", "func F() int { return len([]int{010: 1}) }", "", "9"}.run(t)
	if vpr, _ := translateSrc(t, "package p\n\nfunc F(a [010]int) int { return len(a) }\n"); strings.Contains(vpr, "10") && !strings.Contains(vpr, "8") {
		t.Errorf("[010]int has ten elements:\n%s", vpr)
	}
}

// TestForeignRealmCallsOurs: what another realm may hand our function or method
// is checked where our library call writes it.
func TestForeignRealmCallsOurs(t *testing.T) {
	setGnoRoot(t)
	vpr, tr := realmRun(t, "../../fp/foreign_realm_calls_our_method_with_its_object/realms", "witness.gno")
	if errs := tr.refusals(); len(errs) != 0 || !strings.Contains(vpr, "assert rlm(b) == 1") {
		t.Errorf("no check of b, refusals %q", errs)
	}
	for _, d := range []string{"rule_kept_after_a_library_writes_a_hidden_field", "rule_kept_after_a_library_writes_an_element", "rule_kept_after_a_library_writes_at_start"} {
		vpr, _ := realmRun(t, "../../fp/"+d+"/realms", "witness.gno")
		body := vpr[strings.Index(vpr, "\nmethod F("):]
		if strings.Contains(body, "every entry re-establishes it") {
			t.Errorf("%s: the rule is taken for granted after the call:\n%s", d, body)
		}
	}
}

// TestForeignRunsEveryKind: another realm may run the methods of whatever
// value of ours it is given, one with no memory too, and hands them its objects.
func TestForeignRunsEveryKind(t *testing.T) {
	setGnoRoot(t)
	const row = "fp/foreign_object_our_method_keeps_in_a_library_object/realms"
	const visit = "Visit(b *num.Box) {\n\tk := num.NewK(b)\n\tk.Set()\n}\n\n"
	for _, c := range [][3]string{
		{"a struct with no fields", "type V struct{}\n\nfunc (V) " + visit, "oth.Each(V{})"},
		{"a number", "type V int\n\nfunc (V) " + visit, "oth.Each(V(5))"},
		{"a nil slice", "type V []int\n\nfunc (V) " + visit, "oth.Each(V(nil))"},
		{"a map", "type V map[int]int\n\nfunc (V) " + visit, "oth.Each(V{})"},
		{"a nil function", "type V func()\n\nfunc (V) " + visit, "oth.Each(V(nil))"},
		{"a nil pointer", "type V struct{}\n\nfunc (*V) " + visit, "var p *V\n\toth.Each(p)"},
		{"a pointer", "type V struct{ n int }\n\nfunc (*V) " + visit, "oth.Each(&V{})"},
		{"a method of an embedded value", "type U struct{}\n\nfunc (U) " + visit + "type V struct{ U }\n\n", "oth.Each(V{})"},
		{"a method of an embedded pointer", "type U struct{}\n\nfunc (*U) " + visit + "type V struct{ *U }\n\n", "oth.Each(V{})"},
		{"an interface variable", "type V struct{}\n\nfunc (V) " + visit, "var v oth.Visitor = V{}\n\toth.Each(v)"},
		{"an any", "type V struct{}\n\nfunc (V) " + visit, "var v any = V{}\n\toth.Any(v)"},
		{"one of several", "type V struct{}\n\nfunc (V) " + visit, "oth.All(nil, V{})"},
		{"in a list", "type V struct{}\n\nfunc (V) " + visit, "oth.All([]oth.Visitor{V{}}...)"},
	} {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(row)); err != nil {
			t.Fatal(err)
		}
		oth, _ := os.ReadFile(filepath.Join(dir, "oth.gno"))
		put := func(name, src string) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put("oth.gno", string(oth)+"\nfunc Any(v any) { v.(Visitor).Visit(B) }\n\nfunc All(vs ...Visitor) { vs[len(vs)-1].Visit(B) }\n")
		put("witness.gno", "// PKGPATH: gno.land/r/demo/wit\npackage wit\n\nimport (\n\t\"gno.land/p/demo/num\"\n\t\"gno.land/r/demo/oth\"\n)\n\n"+c[1]+
			"// @ ensures result == 5\nfunc F(cur realm) int {\n\t"+c[2]+"\n\treturn 5\n}\n")
		vpr, tr := realmRunAt(t, dir, "witness.gno")
		if len(tr.refusals()) == 0 && !strings.Contains(vpr, "rlm(k.num_K_b) == 1") {
			t.Errorf("%s: nothing checks the box the library object keeps", c[0])
		}
	}
}
