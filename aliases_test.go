package main

import (
	"strings"
	"testing"
)

// TestSiblingWritesByAnotherName: a file of the package that is not in this run
// breaks an invariant through a second name for the object, or in its init. No
// scan finds every way to, so any code there refuses every invariant.
func TestSiblingWritesByAnotherName(t *testing.T) {
	const main = `// PKGPATH: gno.land/r/demo/wit
package wit

type Box struct{ n int; m map[string]int }

// @ invariant p != nil && owns(p) && *p == 0
// @ invariant m != nil && owns(m) && !has(m, "a")
// @ invariant n == 0
// @ invariant b != nil && owns(b.n) && b.n == 0
// @ invariant len(s) == 1 && ownsAll(s) && s[0] == 0

var p = new(int)
var m = map[string]int{}
var n int
var b = &Box{}
var s = []int{0}
var other = map[string]int{}

// @ ensures result == 0
func Look() int { return *p + n + b.n }
func put(k string) { m[k] = 0 }
func Keep() { p2 := p; _ = p2; m2 := m; _ = m2; b2 := b; _ = b2; s2 := s; _ = s2 }
`
	bad := []string{
		`func Put() { x := p; *x = 1 }`,
		`func Put() { x := m; x["a"] = 1 }`,
		`func Put() { *get() = 1 }; func get() *int { return p }`,
		`func Put() { set(p) }; func set(q *int) { *q = 1 }`,
		`func Put() { x := []*int{p}; *x[0] = 1 }`,
		`func Put() { x := []*int{p}; for _, q := range x { *q = 1 } }`,
		`func Put() { x := b; x.n = 1 }`,
		`func Put() { x := &n; *x = 1 }`,
		`func Put() { x := m; delete(x, "b") }`,
		`func Put() { x := struct{ q *int }{p}; *x.q = 1 }`,
		`func Put() { var i any = p; *(i.(*int)) = 1 }`,
		`func Put() { f := func() *int { return p }; *f() = 1 }`,
		`func Put() { var x map[string]int; x = m; x["a"]++ }`,
		`type L map[string]int; func (l L) put() { l["a"] = 1 }; func Put() { L(m).put() }`,
		`var q = p; func Put() { *q = 1 }`,
		`var q = m; func Put() { q["a"] = 1 }`,
		`func init() { n = 1 }`,
		`func init() { x := p; *x = 1 }`,
		`var _ = func() int { n = 1; return 0 }()`,
		`var _ = setn(); func setn() int { n = 1; return 0 }`,
		`func init() { put("a") }`,
		`func init() { b.n = 1 }`,
		`func init() { defer func() { n = 1 }() }`,
		`var q = func() { x := p; *x = 1 }; func Put() { q() }`,
		`func Put() { put("a") }`,
		`func Put() { _ = append(s[:0], 5) }`,
		`type L []int; func Put() { x := L(s); x[0] = 5 }`,
	}
	caught := func(sibling string) bool {
		src := strings.NewReplacer("; func", "\nfunc", "; type", "\ntype").Replace(sibling)
		_, tr := translateIn(t, map[string]string{"w.gno": main, "sib.gno": "package wit\n\n" + src + "\n"}, "w.gno")
		return strings.Count(strings.Join(tr.refusals(), "\n"), "unsupported: the invariant ") == 5
	}
	for _, s := range bad {
		if !caught(s) {
			t.Errorf("not refused: %s", s)
		}
	}
	if caught("type Money int; const Max Money = 9") {
		t.Error("refused for a file without code")
	}
}

// TestLiteralWritesByAnotherName: a function kept in a package variable owes
// nothing, so an invariant it can break through a second name is refused.
func TestLiteralWritesByAnotherName(t *testing.T) {
	const src = "package p\n\n// @ invariant m != nil && owns(m) && !has(m, \"a\")\nvar m = map[string]int{}\n\nvar other = map[string]int{}\n\nvar hook = func() { BODY }\n\nfunc Run() { hook() }\n"
	for body, bad := range map[string]bool{
		`x := m; x["a"] = 1`:                                    true,
		`x := m; delete(x, "b")`:                                true,
		`var x map[string]int; x = m; x["a"]++`:                 true,
		`x := []map[string]int{m}; x[0]["a"] = 1`:               true,
		`x := struct{ q map[string]int }{m}; x.q["a"]++`:        true,
		`var i any = m; i.(map[string]int)["a"] = 1`:            true,
		`f := func() map[string]int { return m }; f()["a"] = 1`: true,
		`x := map[string]int{}; x["a"] = 1`:                     false,
		`other["a"] = 1`:                                        false,
		`x := m; _ = x["a"]`:                                    false,
	} {
		_, errs := translateSrc(t, strings.Replace(src, "BODY", body, 1))
		if got := strings.Contains(strings.Join(errs, "\n"), "owes no promise"); got != bad {
			t.Errorf("%s: refused %v, want %v: %v", body, got, bad, errs)
		}
	}
}
