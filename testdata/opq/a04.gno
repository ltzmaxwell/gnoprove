package a04

import "x/lib"

// function returned by opaque callee, then called
// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	f := lib.Mk(p)
	p.X = 0
	f()
	return p.X
}
