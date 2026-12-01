package tmpty5

import "x/lib"

// A hoisted call result from the loop init is still live in the body.
// @ requires acc(p.X)
// @ ensures acc(p.X) && res0 == 0
func F(p *lib.T) int {
	lib.Keep(p)
	v := p.X
	for q := lib.Id(p); q != nil; q = nil {
		lib.Fire()
	}
	return p.X - v
}
