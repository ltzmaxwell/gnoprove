package main

import (
	"strings"
	"testing"
)

// TestSiblingWritesByAnotherName: a file of the package that is not in this run
// breaks an invariant through a second name for the object, or in its init.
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
	good := []string{
		`func Put() { x := map[string]int{}; x["a"] = 1 }`,
		`func Put() { x := new(int); *x = 1 }`,
		`func Put() { other["a"] = 1 }`,
		`func Put() { x := []int{1}; x[0] = 2; x = append(x, 3) }`,
		`var mine = map[string]int{}; func Put() { mine["a"] = 1; for k := range mine { delete(mine, k) } }`,
		`func init() { other["a"] = 1 }`,
		`func Get() int { return *p + n + b.n }`,
		`func Get() int { x := m; return x["a"] }`,
		`func Get() []int { return append([]int(nil), s...) }`,
		`func Put() { x := append([]int{}, s...); x[0] = 5 }`,
	}
	caught := func(sibling string) bool {
		src := strings.NewReplacer("; func", "\nfunc", "; type", "\ntype").Replace(sibling)
		_, tr := translateIn(t, map[string]string{"w.gno": main, "sib.gno": "package wit\n\n" + src + "\n"}, "w.gno")
		return strings.Contains(strings.Join(tr.refusals(), "\n"), "not checked in this run")
	}
	for _, s := range bad {
		if !caught(s) {
			t.Errorf("not refused: %s", s)
		}
	}
	for _, s := range good {
		if caught(s) {
			t.Errorf("refused: %s", s)
		}
	}
}
