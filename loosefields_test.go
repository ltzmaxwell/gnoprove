package main

import (
	"strings"
	"testing"
)

const seqidHead = "package p\n\nimport \"gno.land/p/nt/seqid/v0\"\n\nvar _ seqid.ID\n\n"

// TestGivenFieldRefusedInInvariant: a library method may write a field whose
// address outsiders reach, so no invariant may read it.
func TestGivenFieldRefusedInInvariant(t *testing.T) {
	const look = "\n// @ ensures result == 0\nfunc Look() int { return int(%s) }\n"
	for name, c := range map[string]struct {
		decl, read string
		bad        bool
	}{
		"exported field": {"type T struct{ N seqid.ID }\nvar g = &T{}\nfunc Get() *T { return g }\n// @ invariant g != nil && owns(g.N) && g.N == 0\n", "g.N", true},
		"field address":  {"type T struct{ n seqid.ID }\nvar g = &T{}\nfunc Get() *seqid.ID { return &g.n }\n// @ invariant g != nil && owns(g.n) && g.n == 0\n", "g.n", true},
		"number address": {"var n = new(int)\nfunc Get() *int { return n }\n// @ invariant n != nil && owns(n) && *n == 0\n", "*n", true},
		"by a holder":    {"type T struct{ N seqid.ID }\ntype U struct{ T *T }\nvar g = &T{}\nvar u = &U{g}\nfunc Get() *U { return u }\n// @ invariant g != nil && owns(g.N) && g.N == 0\n", "g.N", true},
		"embedded":       {"type t struct{ seqid.ID }\nvar g = &t{}\nfunc Get() interface{ Next() seqid.ID } { return g }\n// @ invariant g != nil && owns(g.ID) && g.ID == 0\n", "g.ID", true},
		"hidden field":   {"type T struct{ n int }\nvar g = &T{}\nfunc Get() *T { return g }\n// @ invariant g != nil && owns(g.n) && g.n == 0\n", "g.n", false},
		"own type":       {"type num int\ntype T struct{ N num }\nvar g = &T{}\nfunc Get() *T { return g }\n// @ invariant g != nil && owns(g.N) && g.N == 0\n", "g.N", false},
		"never handed":   {"type T struct{ N seqid.ID }\nvar g = &T{}\n// @ invariant g != nil && owns(g.N) && g.N == 0\n", "g.N", false},
	} {
		_, errs := translateSrc(t, seqidHead+c.decl+strings.Replace(look, "%s", c.read, 1))
		if got := strings.Contains(strings.Join(errs, "\n"), "a library write there through its address"); got != c.bad {
			t.Errorf("%s: refused %v, want %v: %v", name, got, c.bad, errs)
		}
		if !c.bad && len(errs) > 0 {
			t.Errorf("%s: refused: %v", name, errs)
		}
	}
}
