package a05

import "x/lib"

// function made by the callee over p, run by a second opaque call
// @ ensures res0 == 0
func A05() int {
	p := &lib.T{}
	f := lib.Mk(p)
	p.X = 0
	lib.Run(f)
	return p.X
}
