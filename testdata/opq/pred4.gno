package pred4

import "x/lib"

/*@
predicate P(q *lib.T) { acc(q.X) }
@*/

// @ ensures res == 0
func F(cb func()) (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	cb()
	// @ unfold acc(P(q))
	return q.X - v
}
