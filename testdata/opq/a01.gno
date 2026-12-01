package a01

import "x/lib"

// keep-then-fire: pointer kept by one opaque call, written by a later arg-less one
// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	lib.Keep(p)
	p.X = 0
	lib.Fire()
	return p.X
}
