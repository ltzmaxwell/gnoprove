// PKGPATH: gno.land/r/demo/halfwaythroughasecondvariable
package halfwaythroughasecondvariable

type T struct{ n int }

// @ invariant acc(g.n) && g.n == 0
var g = &T{}

var h = g

var stop = true

// @ ensures result == 0
func Total() int { return g.n }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

func geth() *T { return h }

func Set() {
	if geth() != h || h != g {
		return
	}
	h.n = 5
	if stop {
		panic("x")
	}
	h.n = 0
}
