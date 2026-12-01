package pred2

import "x/lib"

/*@
predicate P(q *lib.T) { acc(q.X) }
@*/

// the instance comes from a callee's ensures, folded from its own precondition
// @ requires acc(q.X) && q.X == 0
// @ ensures acc(P(q))
// @ ensures unfolding P(q) in q.X == 0
func FoldP(q *lib.T) {
	// @ fold acc(P(q))
	_ = q
}

// @ ensures res == 0
func F() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	v := q.X
	FoldP(q)
	lib.Fire()
	// @ unfold acc(P(q))
	return q.X - v
}
