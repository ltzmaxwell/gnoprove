package b06

import "x/lib"

var g = &lib.T{}

// @ requires acc(g.X)
// @ ensures acc(g.X) && g.X == 0
func F() {
	lib.Keep(g)
	g.X = 0
	lib.Fire()
}
