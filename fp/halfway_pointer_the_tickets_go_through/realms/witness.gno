// PKGPATH: gno.land/r/demo/halfwaypointertheticketsgothrough
package halfwaypointertheticketsgothrough

type In struct{ n int }

type T struct{ p *In }

// @ invariant acc(g.p) && acc(g.p.n)
var g = &T{&In{1}}

var stop = true

// @ ensures result
func Ok() bool { return g.p != nil }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

func Set() {
	old := g.p
	g.p = nil
	if stop {
		panic("x")
	}
	g.p = old
}
