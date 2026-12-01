package h1

import "x/lib"

// @ ensures res0 == 0
func H1() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	for lib.FireI() == 0 {
	}
	return q.X
}

// @ ensures res0 == 0
func H2() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	for i := 0; i < 1; i++ {
		lib.Fire()
	}
	return q.X
}
