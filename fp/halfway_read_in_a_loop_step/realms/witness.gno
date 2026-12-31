// PKGPATH: gno.land/r/demo/halfwayreadinaloopstep
package halfwayreadinaloopstep

// @ invariant total == 0
var total int

// @ ensures result == 0
func Total() int { return total }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

type T struct{ n string }

var g *T

func Set() {
	p := g
	for i := 0; i < 0; _ = p.n {
	}
	total = 5
	_ = p.n
	total = 0
}
