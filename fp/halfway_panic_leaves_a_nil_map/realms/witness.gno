// PKGPATH: gno.land/r/demo/halfwaypanicleavesanilmap
package halfwaypanicleavesanilmap

type T struct{ m map[string]int }

// @ invariant owns(g.m)
var g = &T{map[string]int{}}

var stop = true

// @ ensures result
func Ok() bool { return g.m != nil }

type R interface{ Run() }

func Do(cur realm, r R) { r.Run() }

func Set() {
	old := g.m
	g.m = nil
	if stop {
		panic("x")
	}
	g.m = old
}
