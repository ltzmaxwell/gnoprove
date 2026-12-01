package p6

import "x/lib"

// by-reference capture assigned after the literal is created
// @ ensures res0 == 0
func F() int {
	var p *lib.T
	f := func() { lib.Keep(p) }
	p = &lib.T{}
	q := p
	f()
	q.X = 0
	lib.Fire()
	return q.X
}
