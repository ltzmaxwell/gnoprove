package main

import (
	"strings"
	"testing"
)

// TestOneCallGivesAllArguments: f(g()) is read as f(p0, p1), in the files that
// are translated and in those that are only read; where it stays, it is refused.
func TestOneCallGivesAllArguments(t *testing.T) {
	const top = "package p\n\nfunc g() (int, int) { return 1, 2 }\n\nfunc f(a, b int) bool { return a < b }\n\n"
	refusedOrNot(t, top, "cannot be split here to show that order", map[string]bool{
		"func T() bool { return f(g()) }":            false,
		"func T() bool { x := f(g()); return x }":    false,
		"func T() { defer f(g()) }":                  false,
		"func T() bool { return f(1, 2) && f(g()) }": false,
		"func T() {\n\tfor f(g()) {\n\t}\n}":         true,
		"var X = f(g())":                             true,
		"func T(b bool) int {\n\tswitch b {\n\tcase f(g()):\n\t\treturn 1\n\t}\n\treturn 2\n}": true,
	})
	const w = `// PKGPATH: gno.land/r/demo/w
package w

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var keep *avl.Tree

func Get() *avl.Tree { return keep }

// @ requires Tree(t)
func F(cur realm, t *avl.Tree) int {
	keep = t
	fill()
	if _, ok := t.Get("a").(int64); ok {
		return 1
	}
	return 2
}
`
	const o = "package w\n\nimport \"gno.land/p/nt/avl/v0\"\n\nfunc two() (*avl.Tree, any) { return keep, \"x\" }\n\nfunc put(t *avl.Tree, v any) { set(t, v) }\n\ntype setter interface{ Set(string, any) bool }\n\n"
	for fill, bad := range map[string]bool{
		"func set(s setter, v any) { s.Set(\"a\", v) }\n\nfunc fill() { put(two()) }\n":       true,
		"func set(s setter, v any) { s.Set(\"a\", v) }\n\nfunc fill() { defer put(two()) }\n": true,
		"func set(t *avl.Tree, v any) {}\n\nfunc fill() { put(two()) }\n":                     false,
	} {
		out, tr := readOf(t, map[string]string{"w.gno": w, "o.gno": o + fill}, "w.gno")
		if got := strings.Contains(out, "so it is not given back"); got != bad || len(tr.errs) > 0 {
			t.Errorf("the tree is forgotten: %v, want %v; refused: %s\n%s", got, bad, tr.errs, fill)
		}
	}
}

// treeAndLib refuses F, a function whose body has a call of the library num,
// when the call may write the tree that F has a model of.
func treeAndLib(t *testing.T, lib string, calls map[string]bool) {
	t.Helper()
	const top = `// PKGPATH: gno.land/r/demo/w
package w

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var keep *avl.Tree

func Get() *avl.Tree { return keep }

var _ num.Doer

type own struct{ f func() }

func (o own) Give() func() { return o.f }

func (o own) Say() int { return 1 }

func put(fs []func(), f func()) { fs[0] = f }

`
	for call, bad := range calls {
		_, tr := runTempRealms(t, map[string]string{
			"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/num/num.gno":     lib,
			"w.gno":                             top + "func F(cur realm, f func(), k *num.K, q *num.Q) {\n\tt := avl.NewTree()\n\tkeep = t\n\t" + call + "\n\t_ = t.Get(\"a\")\n}\n",
		}, "w.gno")
		errs := strings.Join(tr.errs, "\n")
		if got := strings.Contains(errs, "the model in use says what"); got != bad || !bad && errs != "" {
			t.Errorf("%s: refused %v, want %v\n%s", call, got, bad, errs)
		}
	}
}

// TestCallbackGivesCode: a function of ours that a library runs may give it
// code of others: by its result, or by a store in what the library handed it.
func TestCallbackGivesCode(t *testing.T) {
	const lib = `package num

type Doer interface{ Do() }

type K struct{ n int }

type Q struct{ n int }

type Giver interface{ Give() func() }

type Sayer interface{ Say() int }

func Run(g func() func()) { g()() }

func Fill(g func([]func())) { fs := []func(){nil}; g(fs); fs[0]() }

func Ask(g Giver) { g.Give()() }

func Hear(g Sayer) { g.Say() }

func Count(g func() int) { g() }

func Put(k *Q2, a any) { k.A = a }

type Q2 struct{ A any }

func Hand(g func(*Q2)) { k := &Q2{}; g(k); k.A.(func())() }
`
	treeAndLib(t, lib, map[string]bool{
		"num.Run(func() func() { return f })":       true,
		"num.Fill(func(fs []func()) { fs[0] = f })": true,
		"num.Ask(own{f})":                           true,
		"num.Count(func() int { return 1 })":        false,
		// A store may be a copy, an append, or stand in what the callback calls.
		"num.Fill(func(fs []func()) { copy(fs, []func(){f}) })":                  true,
		"num.Fill(func(fs []func()) { fs = append(fs[:0], f) })":                 true,
		"num.Fill(func(fs []func()) { put(fs, f) })":                             true,
		"num.Fill(func(fs []func()) { defer func() { put(fs, f) }() })":          true,
		"num.Hand(func(k *num.Q2) { num.Put(k, f) })":                            true,
		"g := func(k *num.Q2) { k.A = f }\n\tnum.Hand(func(k *num.Q2) { g(k) })": true,
		"num.Hand(func(k *num.Q2) { n := 1; xs := []int{n}; xs[0] = len(xs) })":  false,
		"num.Fill(func(fs []func()) { var mine []any; mine = append(mine, 1) })": false,
	})
}

// TestPrintedValueHoldsCode: println runs String, which may run what the value
// holds in an any, however far behind a list, a map or a pointer that is.
func TestPrintedValueHoldsCode(t *testing.T) {
	const lib = `package num

type Doer interface{ Do() }

type in struct{ m map[string]*[]any }

type K struct{ x in }

func (k *K) String() string { (*k.x.m["a"])[0].(func())(); return "" }

type Q struct{ n int }

func (q *Q) String() string { return "q" }
`
	treeAndLib(t, lib, map[string]bool{"println(k)": true, "println(q)": false})
}

// TestRuleOverStrings: the prover's lists do not say whether they are strings,
// so a forall over strings that is taken as given is used only where a string is.
func TestRuleOverStrings(t *testing.T) {
	const top = "package p\n\n/*@\npure func ok(s string) bool\n{ len(s) < 5 }\n\npure func both(s string, n int) bool\n{ len(s) < n }\n@*/\n\n"
	const f = "\nfunc F(m map[string]int, xs []int, a string) {}"
	refusedOrNot(t, top, "a list of numbers may stand for", map[string]bool{
		"// @ requires forall s string :: {ok(s)} ok(s)" + f:                                              false,
		"// @ requires forall s string :: {ok(a + s)} ok(a + s)" + f:                                      false,
		"// @ requires forall s string :: {len(s)} len(s) >= 0" + f:                                       true,
		"// @ requires forall s string :: {ok(s), len(s)} ok(s)" + f:                                      false,
		"// @ requires forall s string :: {both(a, len(s))} both(a, len(s))" + f:                          true,
		"// @ requires forall s string :: {ok(s)} {len(s)} ok(s)" + f:                                     true,
		"// @ requires forall s string :: forall r string :: {ok(s), len(r)} ok(s)" + f:                   true,
		"// @ requires forall b address :: {ok(string(b))} ok(string(b))" + f:                             false,
		"// @ requires reads(m)\n// @ requires forall s string :: {has(m, s)} has(m, s) ==> m[s] > 0" + f: false,
		"// @ ensures forall s string :: {len(s)} len(s) >= 0" + f:                                        false,
	})
	const g = "\nfunc F(m map[string]int, xs [3]int, a string) {}"
	refusedOrNot(t, top, "is a list of int and a string is wanted here", map[string]bool{
		"// @ requires ok(xs)" + g:                         true,
		"// @ requires ok(ite(len(a) == 0, xs, xs))" + g:   true,
		"// @ requires reads(m) && has(m, xs)" + g:         true,
		"// @ requires reads(m) && has(m, a) && ok(a)" + g: false,
	})
}

// TestRuleOverReferences: the prover's addresses do not say what they are of.
func TestRuleOverReferences(t *testing.T) {
	const top = "package p\n\ntype S struct{ n int }\n\ntype Q struct{ n int }\n\n/*@\npure func known(p *S) bool\n{ true }\n@*/\n\n"
	refusedOrNot(t, top, "cannot be told from others", map[string]bool{
		"// @ requires forall p *S :: {known(p)} known(p)\nfunc F() {}":            true,
		"// @ requires forall p []int :: {p == nil} p == nil || true\nfunc F() {}": true,
		"// @ ensures forall p *S :: {known(p)} known(p)\nfunc F() {}":             false,
	})
	refusedOrNot(t, top, "argument 1 of known has type", map[string]bool{
		"func F() {\n\tq := &Q{}\n\t// @ assert known(q)\n\t_ = q\n}": true,
		"func F() {\n\tq := &S{}\n\t// @ assert known(q)\n\t_ = q\n}": false,
	})
}

// TestTypeSaysWhoseItIs: a struct or an array belongs to the realm that wrote
// its type, a struct type with no name included, however often it is copied.
func TestTypeSaysWhoseItIs(t *testing.T) {
	const oth = "// PKGPATH: gno.land/r/demo/oth\npackage oth\n\ntype S struct{ N int }\n\ntype A [2]int\n\nvar U struct{ N int }\n\nvar B [2]int\n\nvar SS S\n\nvar AA A\n\nvar IU any = U\n"
	const top = "// PKGPATH: gno.land/r/demo/w\npackage w\n\nimport \"gno.land/r/demo/oth\"\n\ntype T struct{ N int }\n\ntype C [2]int\n\nvar c [2]int\n\nvar l = struct{ M int }{1}\n\nvar _ = oth.B\n\n"
	const cut, build, write = "conversion of a value another realm may hold", "constructing a value of", "write check"
	for src, want := range map[string]string{
		"// @ nopanic\nfunc F(cur realm) int {\n\ts := oth.SS\n\tt := T(s)\n\treturn t.N\n}":      cut,
		"// @ nopanic\nfunc F(cur realm, s oth.S) int {\n\tt := T(s)\n\treturn t.N\n}":            cut,
		"// @ nopanic\nfunc F(cur realm) int {\n\tu := oth.U\n\tt := T(u)\n\treturn t.N\n}":       cut,
		"// @ nopanic\nfunc F(cur realm, u struct{ N int }) int {\n\tt := T(u)\n\treturn t.N\n}":  cut,
		"// @ nopanic\nfunc F(cur realm) int {\n\tb := oth.B\n\tk := C(b)\n\treturn len(k)\n}":    "",
		"// @ nopanic\nfunc F(cur realm) bool { return c == oth.AA }":                             build,
		"// @ nopanic\nfunc F(cur realm) bool { return oth.AA != c }":                             build,
		"// @ nopanic\nfunc F(cur realm) bool { return c == oth.B }":                              "",
		"func F(cur realm) int {\n\tu := oth.U\n\tu.N = 5\n\treturn u.N\n}":                       write,
		"func F(cur realm) int {\n\tu, _ := oth.IU.(struct{ N int })\n\tu.N = 5\n\treturn u.N\n}": write,
		"func F(cur realm) int {\n\tb := oth.B\n\tb[0] = 5\n\treturn b[0]\n}":                     "",
		"// @ nopanic\nfunc F(cur realm) int {\n\tm := l\n\tm.M = 5\n\treturn m.M\n}":             "",
	} {
		out, tr := runTempRealms(t, map[string]string{"oth.gno": oth, "w.gno": top + src + "\n"}, "w.gno")
		errs := strings.Join(tr.refusals(), "\n")
		switch {
		case want == "" && (errs != "" || strings.Contains(out, write)), want == write && !strings.Contains(out, write), want != "" && want != write && !strings.Contains(errs, want):
			t.Errorf("want %q for\n%s\n%s\n%s", want, src, errs, out[max(0, len(out)-900):])
		}
	}
}

// TestMapKeyOfNoBytes: a [0]byte that was stored comes back without its list,
// and the VM stops when a map asks for it.
func TestMapKeyOfNoBytes(t *testing.T) {
	const top = "package p\n\ntype K struct {\n\tn int\n\tz [2][0]uint8\n}\n\n// @ nopanic\n"
	refusedOrNot(t, top, "map keyed on an array of no bytes", map[string]bool{
		"func F(k [0]byte) bool { return map[[0]byte]int{k: 1} != nil }": true,
		"func F(k K) bool { return map[K]int{k: 1} != nil }":             true,
		"func F(k [0]int) bool { return map[[0]int]int{k: 1} != nil }":   false,
		"func F(k [1]byte) bool { return map[[1]byte]int{k: 1} != nil }": false,
	})
}
