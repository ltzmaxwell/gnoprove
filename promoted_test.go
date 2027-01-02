package main

import (
	"strings"
	"testing"
)

// A method promoted from a struct embedded by value gets a place inside the
// outer object. However a library writes the call, a standing rule over that
// object must see that the place is out.
func TestPartGivenOutByAPromotedMethod(t *testing.T) {
	const lib = `package num

type E struct{ N int }

type In struct{ E }

type P struct{ In }

type W struct{ *P }

type X struct{ W }

type Q P

type S interface{ Self() *E }

func (e *E) Self() *E { return e }

func (e *E) me() *E { return e }

func id(p *P) *P { return p }

func wrap(p *P) W { return W{p} }

func ask(s S) *E { return s.Self() }

func (p *P) Out() *E { `
	const realm = `// PKGPATH: gno.land/r/demo/w
package w

import "gno.land/p/demo/num"

// @ invariant g != nil && owns(g.In) && g.In.E.N == 0
var g = &num.P{}

var Kept *num.E

func init() {
	p := &num.P{}
	Kept = p.Out()
	p.In = num.In{}
	g = p
}

func Read(cur realm) int { return g.In.E.N }
`
	for body, out := range map[string]bool{
		"return &E{}":                 false,
		"e := p.In.E; return &e":      false,
		"p.N++; return &E{N: p.In.N}": false,

		"return &p.E":                                        true,
		"return &p.In.E":                                     true,
		"return p.In.E.Self()":                               true,
		"return p.In.Self()":                                 true,
		"return p.Self()":                                    true,
		"return p.me()":                                      true,
		"q := p; return q.Self()":                            true,
		"h := p.Self; return h()":                            true,
		"return (*E).Self(&p.E)":                             true,
		"return id(p).Self()":                                true,
		"return &id(p).E":                                    true,
		"return wrap(p).Self()":                              true,
		"return W{p}.Self()":                                 true,
		"return &W{p}.E":                                     true,
		"return X{W{p}}.Self()":                              true,
		"w := W{p}; return w.Self()":                         true,
		"w := W{p}; return &w.P.E":                           true,
		"return []W{{p}}[0].Self()":                          true,
		"m := map[int]W{1: W{p}}; return m[1].me()":          true,
		"var a any = W{p}; return a.(W).Self()":              true,
		"return func() W { return W{p} }().Self()":           true,
		"return (*Q)(p).Self()":                              true,
		"return ask(p)":                                      true,
		"return ask(W{p})":                                   true,
		"return ask(&X{W{p}})":                               true,
		"return ask((*Q)(p))":                                true,
		"var s S = p; return s.Self()":                       true,
		"var a any = p; return a.(S).Self()":                 true,
		"l := []S{p}; return l[0].Self()":                    true,
		"return struct{ S }{p}.Self()":                       true,
		"f := func(s S) *E { return s.Self() }; return f(p)": true,
	} {
		_, tr := runTempRealms(t, map[string]string{
			"p/gno.land/p/demo/num/gnomod.toml": "module = \"gno.land/p/demo/num\"\ngno = \"0.9\"\n",
			"p/gno.land/p/demo/num/num.gno":     lib + body + " }\n",
			"w.gno":                             realm,
		}, "w.gno")
		errs := strings.Join(tr.errs, "\n")
		if said := strings.Contains(errs, "left the realm"); said != out || !out && errs != "" {
			t.Errorf("%s: a place inside g is out: %v, but the run says %q", body, out, errs)
		}
	}
}
