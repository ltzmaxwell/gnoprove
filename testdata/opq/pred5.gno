package pred5

import "x/lib"

/*@
predicate P(q *lib.T, k int) { acc(q.X) && k >= 0 }
@*/

// @ ensures res == 0
func F() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q, 0))
	lib.Fire()
	// @ unfold acc(P(q, 0))
	return q.X - v
}
