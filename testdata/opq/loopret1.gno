package l1

import "x/lib"

// @ requires acc(q.X)
// @ ensures acc(q.X) && q.X == 0
func R1(q *lib.T) {
	lib.Keep(q)
	q.X = 0
	for i := 0; i < 1; i++ {
		lib.Fire()
		return
	}
}
