package p4

import "x/lib"

// @ ensures acc(res0.X)
func mk() *lib.T {
	p := &lib.T{}
	lib.Keep(p)
	return p
}

// own callee exposes and returns
// @ ensures res0 == 0
func F() int {
	q := mk()
	q.X = 0
	lib.Fire()
	return q.X
}
