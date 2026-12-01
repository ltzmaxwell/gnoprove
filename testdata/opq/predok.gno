package predok

import "x/lib"

/*@
predicate P(q *lib.T) { acc(q.X) }
@*/

// (a) fold, no opaque call, unfold: the value is still known
// @ ensures res == 0
func Kept() (res int) {
	q := &lib.T{}
	q.X = 0
	// @ fold acc(P(q))
	// @ unfold acc(P(q))
	return q.X
}

// (b) fold, opaque call, unfold, write: what the body establishes after it
// @ ensures res == 1
func Honest() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	// @ fold acc(P(q))
	lib.Fire()
	// @ unfold acc(P(q))
	q.X = 1
	return q.X
}
