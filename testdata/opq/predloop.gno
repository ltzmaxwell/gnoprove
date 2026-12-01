package pl

import "x/lib"

/*@
predicate P(q *lib.T) { acc(q.X) }
@*/

// @ ensures res == 0
func F() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @ fold acc(P(q))
	for i := 0; i < 1; i = i + 1 {
		lib.Fire()
	}
	// @ unfold acc(P(q))
	return q.X - v
}
