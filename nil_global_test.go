package main

import (
	"strings"
	"testing"
)

// TestNoTicketBelowNil (FP-192): a map or pointer variable may be nil at an
// entry, so the ticket for what it holds is asked for only when it is not.
func TestNoTicketBelowNil(t *testing.T) {
	const head = "package p\n\ntype N struct{ V int }\n\n" +
		"// @ requires n != nil\n// @ preserves owns(n.V)\nfunc read(n *N) int { return n.V }\n\n"
	for _, c := range []struct {
		name, src, loc string
		guard          bool
	}{
		{"map never set", "var g map[int]int\n\nfunc F() int { return g[1] }\n\nfunc W() { delete(g, 2) }", "map_Int_Int", true},
		{"map made at the start", "var g = map[int]int{}\n\nfunc F() int { return g[1] }\n\nfunc W() { delete(g, 2) }", "map_Int_Int", false},
		{"map set to nil later", "var g = map[int]int{}\n\nfunc F() int { return g[1] }\n\nfunc W() { delete(g, 2) }\n\nfunc D() { g = nil }", "map_Int_Int", true},
		{"pointer", "var g *N\n\nfunc F() int { return read(g) }\n\nfunc D() { g = &N{} }", "N_V", true},
		{"pointer in a literal", "var g *N\n\nfunc F() int {\n\tf := func() int { return read(g) }\n\treturn f()\n}\n\nfunc D() { g = &N{} }", "N_V", true},
		{"pointer made at the start", "var g = &N{}\n\nfunc F() int { return read(g) }\n\nfunc D() { g = &N{} }", "N_V", false},
	} {
		vpr, _ := translateSrc(t, head+c.src+"\n")
		seen := 0
		for _, l := range strings.Split(vpr, "\n") {
			l = strings.TrimSpace(l)
			n := strings.Count(l, "acc(globals().glob_g."+c.loc)
			if n == 0 || !strings.HasPrefix(l, "requires ") && !strings.HasPrefix(l, "ensures ") {
				continue
			}
			seen++
			if n != 1 {
				t.Errorf("%s: one ticket asked for %d times:\n%s", c.name, n, l)
			}
			if got := strings.Contains(l, "globals().glob_g != null ==> acc(globals().glob_g."+c.loc); got != c.guard {
				t.Errorf("%s: guarded = %v, want %v:\n%s", c.name, got, c.guard, l)
			}
		}
		if seen == 0 {
			t.Errorf("%s: no ticket for %s", c.name, c.loc)
		}
	}
}

// TestGuardedTicketsMerge: a ticket behind its own nil check is the same
// ticket, so a contract holds it once, at the larger share.
func TestGuardedTicketsMerge(t *testing.T) {
	got := dedupAccLocations([]string{
		"requires acc(g.f, 1/2)",
		"requires acc(g) && (g != null ==> acc(g.f))",
		"requires (g != null ==> acc(g.f)) && x > 0",
	})
	want := "requires acc(g) && (g != null ==> acc(g.f))|requires (g != null ==> acc(g.f)) && x > 0"
	if s := strings.Join(got, "|"); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
	for in, out := range map[string]string{
		"(g != null ==> acc(g.f))":  "acc(g.f)",
		"(g != null ==> acc(h.f))":  "(g != null ==> acc(h.f))",
		"(true ==> (acc(g.f)))":     "(true ==> (acc(g.f)))",
		"(a != null) && (acc(b.f))": "(a != null) && (acc(b.f))",
	} {
		if s := unguarded(in); s != out {
			t.Errorf("unguarded(%s) = %s", in, s)
		}
	}
}
