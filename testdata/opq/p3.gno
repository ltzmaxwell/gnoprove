package p3

import "x/lib"

func fire() { lib.Fire() }

// own callee fires
// @ ensures res0 == 0
func F() int {
	p := &lib.T{}
	lib.Keep(p)
	p.X = 0
	fire()
	return p.X
}
