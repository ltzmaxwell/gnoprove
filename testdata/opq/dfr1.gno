package dfr1

import "x/lib"

// @ ensures acc(res0.X) && res0.X == 1
func F() *lib.T {
	defer lib.Fire()
	p := &lib.T{}
	lib.Keep(p)
	r := lib.Get()
	p.X = 1
	q := &lib.C1{} // after every opaque call: only the exit forget walks it
	_ = r
	_ = q
	return p
}
