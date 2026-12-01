package pp

import "x/lib"

/*@raw
    predicate A(q: Ref) { acc(q.lib_T_X) } predicate B(q: Ref) { acc(q.lib_T_X) }
@*/

// @ ensures res == 0
func F() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @raw fold acc(B(q))
	lib.Fire()
	// @raw unfold acc(B(q))
	return q.X - v
}
