package p2

import "x/lib"

var g = &lib.T{}

func init() { lib.Keep(g) }

// package variable exposed in init
// @ requires acc(g.X)
// @ ensures acc(g.X) && g.X == 0
func F() {
	g.X = 0
	lib.Fire()
}
