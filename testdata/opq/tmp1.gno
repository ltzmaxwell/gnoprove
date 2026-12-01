package tmp1

import "x/lib"

// reference temporary: mk()'s result waits in a hoisted temp while fire() runs
// @ ensures acc(res0.X) && res0.X == 0
func mk() *lib.T {
	p := &lib.T{}
	lib.Keep(p)
	p.X = 0
	return p
}

// @ requires acc(p.X)
// @ ensures acc(p.X) && p.X == old(p.X) && res0 == p.X
func first(p *lib.T, _ int) int {
	return p.X
}

func fire() int {
	lib.Fire()
	return 0
}

// @ ensures res0 == 0
func F() int {
	return first(mk(), fire())
}
