package main

import (
	"strings"
	"testing"
)

// Go compares a named struct with an unnamed one that has the same fields; the
// generated file has a type for each, and the prover gives the whole file up.
func TestTwoStructTypesCompared(t *testing.T) {
	const decls = "package p\n\ntype V struct{ a, b int }\n\nfunc h() struct{ a, b int } { return struct{ a, b int }{3, 4} }\n\n"
	for src, refused := range map[string]bool{
		"func F(v V) bool { return v == h() }\n":                                true,
		"func F(v V) bool { return h() != v }\n":                                true,
		"func F(p *V, l []struct{ a, b int }) bool { return *p == l[0] }\n":     true,
		"func F(v V) int { switch v { case h(): return 1 }; return 2 }\n":       true,
		"func F(v V) bool { u := V(h()); return v == u }\n":                     false,
		"func F(v V) bool { var u V = h(); return v == u && v != (V{1, 2}) }\n": false,
		"func F(u struct{ a, b int }) bool { return u == h() }\n":               false,
		"type U = struct{ a, b int }\nfunc F(u U) bool { return u == h() }\n":   false,
		"func F(a, b [2]V) bool { return a == b }\n":                            false,
	} {
		_, errs := translateSrc(t, decls+src)
		if got := strings.Contains(strings.Join(errs, "\n"), "so put one in a variable of the other's type"); got != refused || !refused && len(errs) > 0 {
			t.Errorf("%srefused %v, want %v: %v", src, got, refused, errs)
		}
	}
}

// A program that Go's type checker refuses gets an answer all the same.
func TestWrongTypesNoPanic(t *testing.T) {
	for _, src := range []string{
		"func F() int { return V{1, 2, 3}.a }\n",
		"func F(v V) bool { return v == nowhere() }\n",
		"func F(v V) int { switch nowhere() { case v: return 1 }; return 2 }\n",
	} {
		translateSrc(t, "package p\n\ntype V struct{ a, b int }\n\n"+src)
	}
}
