package tmpty1

import "x/lib"

// A hoisted call result is a name for the object Keep stored.
// @ ensures res0 == 0
func F(p *lib.T) int {
	v := p.X
	lib.Keep(lib.Id(p))
	lib.Fire()
	return p.X - v
}

