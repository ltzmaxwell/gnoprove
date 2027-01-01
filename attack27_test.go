package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLineDirectivePastTheEnd: a line number the file does not have is
// refused like any other line directive.
func TestLineDirectivePastTheEnd(t *testing.T) {
	const src = "package p\n\n//line x.gno:99999999\n// @ ensures result == 1\nfunc F() int { return 1 }\n"
	_, tr := readOf(t, map[string]string{"p.gno": src}, "p.gno")
	if got := strings.Join(tr.errs, "\n"); !strings.Contains(got, "a line directive") {
		t.Errorf("not refused: %q", got)
	}
}

// TestUnreadPromiseFile: promises in X.spec.gno count only with -spec, so a
// run that leaves the file out names it.
func TestUnreadPromiseFile(t *testing.T) {
	dir := t.TempDir()
	src, spec := filepath.Join(dir, "a.gno"), filepath.Join(dir, "a.spec.gno")
	for _, path := range []string{src, spec} {
		if err := os.WriteFile(path, []byte("package a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := unreadSidecars([]string{src}); !slices.Equal(got, []string{spec}) {
		t.Errorf("not named: %v", got)
	}
	if got := unreadSidecars([]string{src, spec}); len(got) > 0 {
		t.Errorf("read as a package file, yet named: %v", got)
	}
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	sidecarSpecFlag = spec
	if got := unreadSidecars([]string{src}); len(got) > 0 {
		t.Errorf("given with -spec, yet named: %v", got)
	}
}

// TestConstantCarriesCode: a constant whose type has methods of ours hands
// those methods over like any other value of that type.
func TestConstantCarriesCode(t *testing.T) {
	const sink = `// PKGPATH: gno.land/r/demo/w
package w

// @ invariant a == b
var a, b int

type T int

type N int

const (
	X T = 1
	Y N = 1
)

func (T) Error() string {
	a++
	if a > 0 {
		panic("x")
	}
	b++
	return ""
}

func F(cur realm, g func(any)) int {
	CALL
	return a - b
}
`
	for call, bad := range map[string]bool{"g(X)": true, "g(X + 1)": true, "g(T(1))": true, "g(Y)": false, "g(1)": false} {
		_, tr := runTempRealms(t, map[string]string{"w.gno": strings.Replace(sink, "CALL", call, 1)}, "w.gno")
		if errs := strings.Join(tr.errs, "\n"); strings.Contains(errs, "which is given code") != bad || !bad && errs != "" {
			t.Errorf("%s: refused must be %v\n%s", call, bad, errs)
		}
	}
	const lib = "package num\n\ntype Giver interface{ Give() func() }\n\ntype K struct{}\n\ntype Q struct{}\n\ntype Doer interface{}\n\nfunc Go(v any) { v.(Giver).Give()() }\n"
	const top = `// PKGPATH: gno.land/r/demo/w
package w

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var keep *avl.Tree

var cb func()

type T int

const X T = 1

func (T) Give() func() { return cb }

func Get() *avl.Tree { return keep }

func F(cur realm, f func()) {
	cb = f
	t := avl.NewTree()
	keep = t
	num.Go(X)
	_ = t.Get("a")
}
`
	_, tr := runTempRealms(t, map[string]string{
		"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
		"p/gno.land/p/demo/num/num.gno":     lib,
		"w.gno":                             top,
	}, "w.gno")
	if errs := strings.Join(tr.errs, "\n"); !strings.Contains(errs, "the model in use says what") {
		t.Errorf("a constant given to a library beside a tree is not refused: %q", errs)
	}
}

// TestBareInterfaceCompared: any(nil) beside a pointer, and any(1) beside a
// constant with no type, lose their conversion on the VM.
func TestBareInterfaceCompared(t *testing.T) {
	const top = "package p\n\ntype P struct{ n int }\n\nconst k int = 1\n\n"
	refusedOrNot(t, top, "the VM drops the conversion", map[string]bool{
		"func F(p *P) bool { return any(nil) == p }":                                           true,
		"func F() bool { return any(1) == 1 }":                                                 true,
		"func F() bool { return any(true) != (k < 2) }":                                        true,
		"func F() bool { return \"a\" == any(any(\"a\")) }":                                    true,
		"func F(p *P) int {\n\tswitch p {\n\tcase any(nil):\n\t\treturn 1\n\t}\n\treturn 0\n}": true,
		"func F(x any) bool { return x == any(1) }":                                            false,
		"func F(x int) bool { return any(1) == x }":                                            false,
		"func F() bool { return any(1) == k }":                                                 false,
		"func F() bool { return any(1) == any(int64(1)) }":                                     false,
		"func F(x any) bool { return x == nil }":                                               false,
	})
}

// TestStartValueUnderARule: a first value runs before init makes the rule true,
// so it may not run code that takes the rule as given.
func TestStartValueUnderARule(t *testing.T) {
	const head = "// @ invariant late == 5\nvar late int\n\nfunc init() { late = 5 }\n\ntype T struct{}\n\n// @ ensures result == 5\nfunc (T) Get() int { return late }\n\n" +
		"type I interface{ Get() int }\n\nfunc fi(i I) int { return i.Get() }\n\nfunc seven() int { return 7 }\n\nfunc Make() *plain { return &plain{n: 1} }\n\nfunc Late() int { return late }\n\n// @ ensures result == late + 2\nfunc Told() int { return 7 }\n\ntype plain struct{ n int }\n\n"
	// A library that gets nothing of ours runs nothing of ours.
	sorts := map[string]string{
		"InOrder()": "func InOrder() bool { return sort.IntsAreSorted([]int{1, 2}) }",
		"Handed()":  "func Handed() bool { return sort.IsSorted(S{}) }",
	}
	for start, bad := range map[string]bool{
		"T{}.Get()": true, "fi(T{})": true, "T.Get(T{})": true, "any(T{}).(I).Get()": true, "errors.New(\"x\")": false, "seven()": false, "plain{1}.n": false,
		"Make()": false, "Late()": true, "Told()": true, "InOrder()": false, "Handed()": true,
	} {
		src := head + "var v = " + start
		if strings.Contains(start, "errors") {
			src = "import \"errors\"\n\n" + src
		}
		if fn := sorts[start]; fn != "" {
			src = "import \"sort\"\n\n" + src + "\n\ntype S struct{}\n\nfunc (S) Len() int { return late }\nfunc (S) Less(i, j int) bool { return i < j }\nfunc (S) Swap(i, j int) {}\n\n" + fn
		}
		want := ""
		if bad {
			want = "no rule holds there yet"
		}
		refusedWith(t, want, src, nil)
	}
	refusedWith(t, "no rule holds there yet", "type T struct{ n, m int }\n\n// @ invariant T(t): t.n == t.m\n\n// @ ensures result == 0\nfunc Use(t *T) int { return t.n - t.m }\n\nvar v = Use(&T{3, 0})", nil)
}

// TestPromisesApartAreInferredFrom: what a -spec file promises is known before
// the inference runs, as the source's own lines are.
func TestPromisesApartAreInferredFrom(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "p.spec.gno")
	if err := os.WriteFile(spec, []byte("package p\n\n// @ nopanic\n// @ ensures result == 7\nfunc F(n int) int\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	defer func(was string) { sidecarSpecFlag = was }(sidecarSpecFlag)
	sidecarSpecFlag = spec
	refusedWith(t, "nopanic needs a decreases clause on recursion in F", "func F(n int) int { return F(n) + 1 }", nil)
}

// TestStringRuleBesideNumberKeys: [1]int{300} is no string, yet a map keyed by
// such lists reads like one keyed by strings.
func TestStringRuleBesideNumberKeys(t *testing.T) {
	const f = "// @ requires reads(m)\n// @ requires forall s string :: {has(m, s)} len(s) == 1 && !has(m, s) ==> s[0] <= 255\n// @ ensures result == 5\n" +
		"func B(m map[string]int) int {\n\tm2 := map[KEY]int{}\n\t_ = m2\n\treturn 5\n}"
	for key, want := range map[string]string{"[1]int": "has lists of numbers for keys", "[1]byte": "", "string": "", "int": ""} {
		refusedWith(t, want, strings.Replace(f, "KEY", key, 1), nil)
	}
}

// TestOnlyAvlNewTreeIsEmpty: a library may have a NewTree of its own, and
// nothing says its tree starts empty.
func TestOnlyAvlNewTreeIsEmpty(t *testing.T) {
	for pkg, empty := range map[string]bool{"num": false, "avl": true} {
		_, tr := runTempRealms(t, map[string]string{
			"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/num/num.gno":     "package num\n\nimport \"gno.land/p/nt/avl/v0\"\n\nfunc NewTree() *avl.Tree {\n\tt := avl.NewTree()\n\tt.Set(\"k\", 1)\n\treturn t\n}\n",
			"w.gno": "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport (\n\t\"gno.land/p/demo/num\"\n\t\"gno.land/p/nt/avl/v0\"\n)\n\n// @ use \"avl/objects\" V\n\ntype V struct{ n int }\n\nvar _ *avl.Tree\n\nvar _ = num.NewTree\n\n" +
				"// @ invariant !has(tr, \"k\")\nvar tr = " + pkg + ".NewTree()\n\n// @ ensures result\nfunc F(cur realm) bool { return !tr.Has(\"k\") }\n",
		}, "w.gno")
		if got := strings.Contains(strings.Join(tr.oracleChecked, "\n"), "starts empty"); got != empty {
			t.Errorf("%s.NewTree() starts empty: %v, want %v", pkg, got, empty)
		}
	}
}

// TestOneTicketPerStartValue: a starting value gives its ticket once.
func TestOneTicketPerStartValue(t *testing.T) {
	const rule, twice = "// @ invariant owns(ASet(s))\n", "a second ticket for the same starting value"
	for rules, want := range map[string]string{rule: "", rule + rule: twice, "// @ invariant owns(ASet(s)) && owns(ASet(s))\n": twice, rule + "// @ invariant owns(ASet(other))\n": ""} {
		refusedWith(t, want, "import \"gno.land/p/nt/addrset/v0\"\n\n// @ use \"addrset/set\"\n\nvar other = addrset.Set{}\n\n"+rules+"var s = addrset.Set{}\n\nfunc Has() bool { return s.Has(\"x\") || other.Has(\"x\") }", nil)
	}
}

// TestValueOfAnotherRealmStopsHalfway: the VM stops where a value another
// realm holds is converted, written or not, and where its copy is written to.
func TestValueOfAnotherRealmStopsHalfway(t *testing.T) {
	const oth = "// PKGPATH: gno.land/r/demo/oth\npackage oth\n\ntype S struct{ N int }\n\nvar SS S\n\nvar U struct{ N int }\n\nvar B [2]int\n\nvar X = map[string]int{}\n\nvar Names = []string{\"a\"}\n"
	const top = "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"gno.land/r/demo/oth\"\n\ntype T struct{ N int }\n\ntype PT *T\n\ntype C [2]int\n\ntype List []string\n\nvar list List\n\nvar un = oth.U\n\n// @ invariant total == 0\nvar total int\n\n" +
		"func Do(cur realm, run func(func())) { run(Set) }\n\nfunc Set() {\n\tvar v T\n\tp := &T{}\n\ttotal = 5\n\t%\n\ttotal = 0\n\t_, _ = v, p\n}\n"
	for line, bad := range map[string]bool{
		"_ = T(oth.SS)": true, "_ = any(oth.X)": true, "list = oth.Names": true, "s := oth.SS; s.N = 2": true, "un.N = 1": true,
		"_ = T(v)": false, "_ = C(oth.B)": false, "_ = PT(p)": false, "v.N = 1": false,
	} {
		_, tr := runTempRealms(t, map[string]string{"oth.gno": oth, "w.gno": strings.Replace(top, "%", line, 1)}, "w.gno")
		errs := strings.Join(tr.refusals(), "\n")
		if got := strings.Contains(errs, "stop its panic"); got != bad || !bad && errs != "" {
			t.Errorf("%s: refused %v, want %v\n%s", line, got, bad, errs)
		}
	}
}

// TestPureCallOwesNoRule: a call the model reads as a pure function is asked
// nothing, so what it may stop is printed, whoever else runs our code.
func TestPureCallOwesNoRule(t *testing.T) {
	const src = "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"strings\"\n\n// @ invariant total == 0\nvar total int\n\nvar n = -1\n\nfunc isA(r rune) bool { return r == 'a' }\n\nfunc Index(s string) int { return strings.IndexFunc(s, isA) }\n\n" +
		"func Do(cur realm, run func(func())) { run(Set) }\n\nfunc Set() {\n\ttotal = 5\n\t_ = strings.Repeat(\"a\", n)\n\ttotal = 0\n}\n"
	_, tr := runTempRealms(t, map[string]string{"w.gno": src}, "w.gno")
	if got := strings.Join(tr.premises, "\n"); !strings.Contains(got, "no call of strings.Repeat in Set panics") {
		t.Errorf("nothing printed about strings.Repeat: %s", got)
	}
}

// TestTypeRuleBrokenHalfway: a store that converts a value another realm may
// hold can stop, which leaves the T of a type rule as it was written last.
func TestTypeRuleBrokenHalfway(t *testing.T) {
	const top = "type L []int\n\ntype T struct{ N int }\n\n// @ invariant C(c): c.n >= 0\ntype C struct{ n int }\n\n// @ requires owns(c.n)\n// @ ensures owns(c.n)\nfunc (c *C) Bad(xs []int, s struct{ N int }, t T) []int {\n\tvar l L\n\tvar a any\n\tk := 0\n\tc.n = -1\n\t%\n\tc.n = 0\n\t_, _, _ = l, a, k\n\treturn nil\n}"
	for line, prints := range map[string]bool{
		"l = xs": true, "k, l = 1, xs": true, "t = s": true, "if k == 0 {\n\t\treturn L(xs)\n\t}": true, "if k == 0 {\n\t\treturn l\n\t}": true,
		"a = xs": false, "_ = xs": false, "ys := xs\n\t_ = ys": false, "k = 1": false, "if k == 0 {\n\t\treturn xs\n\t}": false,
	} {
		_, tr := runTempRealms(t, map[string]string{"w.gno": "// PKGPATH: gno.land/r/demo/w\npackage w\n\n" + strings.Replace(top, "%", line, 1) + "\n"}, "w.gno")
		if got := strings.Contains(strings.Join(tr.premises, "\n"), "does not panic after it writes to c"); got != prints {
			t.Errorf("%s: printed %v, want %v\n%v", line, got, prints, tr.errs)
		}
	}
}

// TestHalfwayWriteByAnyWay: a local that got the rule's object from a
// parameter, whatever it lay in, writes it like the parameter would.
func TestHalfwayWriteByAnyWay(t *testing.T) {
	const top = "type C struct{ n int }\n\n// @ invariant acc(c.n) && c.n == 0\nvar c = &C{}\n\nvar on = true\n\ntype S struct{ p *C }\n\nfunc Run(s %) {\n\tq := #\n\tq.n = 5\n\tif on {\n\t\tpanic(\"x\")\n\t}\n\tq.n = 0\n}\n\n"
	for _, x := range []struct {
		typ, get, made string
		prints         bool
	}{
		{"S", "s.p", "S{c}", true}, {"[1]*C", "s[0]", "[1]*C{c}", true}, {"[]*C", "s[0]", "[]*C{c}", true}, {"any", "s.(*C)", "c", true}, {"map[int]*C", "s[0]", "map[int]*C{0: c}", true},
		{"S", "&C{n: s.p.n}", "S{c}", false}, {"S", "s.p", "S{}", false},
	} {
		src := strings.NewReplacer("%", x.typ, "#", x.get).Replace(top) + "func Mk() " + x.typ + " { return " + x.made + " }\n"
		_, tr := runTempRealms(t, map[string]string{"w.gno": "// PKGPATH: gno.land/r/demo/w\npackage w\n\n" + src}, "w.gno")
		if got := strings.Contains(strings.Join(tr.premises, "\n"), "panics: Run does not panic after it writes what"); got != x.prints {
			t.Errorf("%s of %s: printed %v, want %v\n%v", x.get, x.made, got, x.prints, tr.errs)
		}
	}
}

// Another run with the same -o replaces the file between writing and proving:
// the verdict must be about the text this run wrote.
func TestProvesTheTextItWrote(t *testing.T) {
	bin, out := t.TempDir(), filepath.Join(t.TempDir(), "x.vpr")
	docker := "#!/bin/sh\nfor a; do case $a in *:/work) d=${a%:/work} ;; /work/*) cat \"$d/${a#/work/}\" ;; esac; done\n"
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(docker), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	defer func(c, w, l bool) { noCache, warmMode, localSolver = c, w, l }(noCache, warmMode, localSolver)
	noCache, warmMode, localSolver = true, false, false
	for _, theirs := range []string{"// theirs\n", ""} { // replaced, or cut and not yet written
		if err := writeVpr(out, []byte("// ours\n")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, []byte(theirs), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := backendRun(out, "").text; !strings.Contains(got, "// ours") || strings.Contains(got, "// theirs") {
			t.Errorf("file replaced by %q: the prover was given %q", theirs, got)
		}
	}
}

// A saved method asks what a call asks: has its receiver an address here?
func TestSavedMethodNeedsAnAddress(t *testing.T) {
	const top = "package p\n\ntype N int\n\nfunc (s *N) Set() { *s = 9 }\n\nfunc (s N) Get() int { return int(s) }\n\ntype B struct{ V N }\n\ntype D struct {\n\tin B\n\txs [2]N\n}\n\nfunc call(f func()) { f() }\n\n"
	refusedOrNot(t, top, "keeps the address of", map[string]bool{
		"func F(b B) { f := b.V.Set; f() }":                                 true,
		"func F(d D) { f := d.in.V.Set; f() }":                              true,
		"func F(d D) { var f func(); f = d.xs[1].Set; f() }":                true,
		"func F(xs [2]N) { call(xs[0].Set) }":                               true,
		"func F() { b := struct{ V N }{6}; f := b.V.Set; f() }":             true,
		"func F() { g := func() { var v N; f := v.Set; f(); _ = v }; g() }": true,
		"func F(v N) { f := v.Set; f() }":                                   false,
		"func F(p *N) { f := p.Set; f() }":                                  false,
		"func F(b B) int { f := b.V.Get; return f() }":                      false,
	})
}
