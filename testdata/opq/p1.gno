package p1

import "x/lib"

// exposed before the function starts (caller: lib.Keep(p); F(p))
// @ requires acc(p.X)
// @ ensures acc(p.X) && res0 == 0
func F(p *lib.T) int {
	p.X = 0
	lib.Fire()
	return p.X
}
