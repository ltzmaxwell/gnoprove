package r1

import "x/lib"

/*@raw
    predicate Q(q: Ref) { acc(q.lib_T_X) }
@*/

// @ ensures res == 0
func F() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @raw fold acc(Q(q))
	lib.Fire()
	// @raw unfold acc(Q(q))
	return q.X - v
}
