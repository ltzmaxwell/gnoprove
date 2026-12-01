package tmpty4

import "x/lib"

// An unnamed result of a function literal is a name at its opaque call.
// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == 0
func F(p *lib.T) {
	g := func() *lib.T {
		lib.Keep(p)
		lib.Fire()
		return p
	}
	g()
}
