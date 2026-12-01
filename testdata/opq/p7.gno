package p7

import "x/lib"

var g = &lib.T{}

// @ requires acc(g.X)
// @ ensures  acc(g.X) && g.X == 0
func F() { defer lib.Fire(); lib.Keep(g); g.X = 0 }
