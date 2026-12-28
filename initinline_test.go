package main

import (
	"regexp"
	"testing"
)

// TestInitializerAddressesParameter: each start-up call has a parameter of its
// own, so after `p = box(x); r = box(x)` neither is &x.
func TestInitializerAddressesParameter(t *testing.T) {
	const head = "package p\n\ntype P struct{ X int }\ntype A struct{ A [2]int }\n\nfunc (p *P) At() *P { return p }\n\nvar n = 5\nvar s = P{1}\nvar q = &s\n\n// @ invariant g == g\n"
	for name, c := range map[string]struct {
		body string
		read bool // start-up reads the call as an expression over the globals
	}{
		"address":          {"var g = box(n)\nfunc box(v int) *int { return &v }", false},
		"of a field":       {"var g = box(s)\nfunc box(v P) *int { return &v.X }", false},
		"method":           {"var g = box(s)\nfunc box(v P) *P { return v.At() }", false},
		"pointer handed":   {"var g = box(q)\nfunc box(v *P) *P { return v }", true},
		"plain expression": {"var g = box(n)\nfunc box(v int) int { return v + 1 }", true},
	} {
		vpr, errs := translateSrc(t, head+c.body+"\n\nfunc Get() bool { return g == g }\n")
		if got := regexp.MustCompile(`glob_g := .*glob_[nsq]\b`).MatchString(vpr); got != c.read || len(errs) > 0 {
			t.Errorf("%s: read as an expression: %v, want %v: %v", name, got, c.read, errs)
		}
	}
}
