package main

import (
	"strings"
	"testing"
)

const afterStartMsg = "a /p/ package cannot change after it has started"

func stopsAfterStart(t *testing.T, path, src string) bool {
	_, tr := translateSrcWithTranslator(t, "// PKGPATH: "+path+"\npackage as\n\n"+src)
	said := strings.Join(tr.refusals(), "\n")
	return strings.Contains(said, afterStartMsg) || strings.Contains(said, "the VM runs such code as its package")
}

// VM: each F stops with "cannot mutate ...: package is immutable post-init".
func TestWritesAfterStartRefused(t *testing.T) {
	for name, src := range map[string]string{
		"variable":         "var n int\n\nfunc F() { n = 5 }\n",
		"field":            "type S struct{ n int }\n\nvar s S\n\nfunc F() { s.n++ }\n",
		"map":              "var m = map[string]int{}\n\nfunc F() { m[\"a\"] = 1 }\n",
		"delete":           "var m = map[string]int{\"a\": 1}\n\nfunc F() { delete(m, \"a\") }\n",
		"copy":             "var l = []int{1, 2}\n\nfunc F() { copy(l, []int{3}) }\n",
		"append in place":  "var l = []int{1, 2}\n\nfunc F() []int { return append(l[:0], 9) }\n",
		"own helper":       "var n int\n\nfunc put(v int) { n = v }\n\nfunc F() { put(3) }\n",
		"handed to helper": "var l = []int{1, 2}\n\nfunc set(x []int) { x[0] = 9 }\n\nfunc F() { set(l) }\n",
		"second name":      "type N struct{ n int }\n\nvar g = &N{}\n\nfunc F() { h := g; h.n = 1 }\n",
		"address":          "var n int\n\nfunc F() { p := &n; *p = 1 }\n",
		"method":           "type N struct{ n int }\n\nvar g = &N{}\n\nfunc (x *N) Set() { x.n = 7 }\n\nfunc F() { g.Set() }\n",
		"interface":        "type N struct{ n int }\n\ntype I interface{ Set() }\n\nvar g I = &N{}\n\nfunc (x *N) Set() { x.n = 7 }\n\nfunc F() { g.Set() }\n",
		"in a method":      "type T struct{}\n\nvar n int\n\nfunc (x *T) F() { n = 1 }\n",
		"start helper too": "var n int\n\nfunc put() { n = 1 }\n\nfunc init() { put() }\n\nfunc F() { put() }\n",
		"called by no one": "var n int\n\nfunc f() { n = 1 }\n",
	} {
		if !stopsAfterStart(t, "gno.land/p/demo/as", src) {
			t.Errorf("%s: not refused", name)
		}
		if stopsAfterStart(t, "gno.land/r/demo/as", src) {
			t.Errorf("%s: refused in a realm", name)
		}
	}
}

func TestWritesBeforeStartEndsAccepted(t *testing.T) {
	for name, src := range map[string]string{
		"init":                 "var n int\n\nfunc init() { n = 1 }\n\nfunc F() int { return n }\n",
		"helper of init":       "var n int\n\nfunc put() { more() }\n\nfunc more() { n = 1 }\n\nfunc init() { put() }\n\nfunc F() int { return n }\n",
		"helper of a start":    "var k int\n\nvar n = first()\n\nfunc first() int { k = 1; return 2 }\n\nfunc F() int { return n + k }\n",
		"the caller's object":  "type N struct{ n int }\n\nfunc (x *N) Set() { x.n = 7 }\n\nfunc F(x *N) { x.Set() }\n",
		"helper of both":       "var l = []int{1, 2}\n\nfunc set(x []int) { x[0] = 9 }\n\nfunc init() { set(l) }\n\nfunc F(x []int) { set(x) }\n",
		"a copy":               "type S struct{ n int }\n\nvar s S\n\nfunc F() int { c := s; c.n = 4; return c.n }\n",
		"a local of that name": "var n int\n\nfunc F() int { n := 1; n++; return n }\n\nfunc G() int { return n }\n",
	} {
		if stopsAfterStart(t, "gno.land/p/demo/as", src) {
			t.Errorf("%s: refused", name)
		}
	}
}

// With no path the package may be a library, so the same write is named.
func TestRangeChangesUnderNoPath(t *testing.T) {
	for src, want := range map[string]bool{
		"package p\n\nvar n int\n\nfunc F() int { n = 5; return n }\n":                                true,
		"package p\n\nvar n int\n\nfunc init() { n = 5 }\n\nfunc F() int { return n }\n":              false,
		"// PKGPATH: gno.land/r/demo/p\npackage p\n\nvar n int\n\nfunc F() int { n = 5; return n }\n": false,
		"// PKGPATH: gno.land/e/demo/p\npackage p\n\nvar n int\n\nfunc F() int { n = 5; return n }\n": true,
	} {
		vpr, tr := translateSrcWithTranslator(t, src)
		if got := strings.Contains(strings.Join(tr.outsideRange(vpr), ";"), outNoPath); got != want {
			t.Errorf("%q: named %v, want %v: %q", src, got, want, tr.outsideRange(vpr))
		}
	}
}
