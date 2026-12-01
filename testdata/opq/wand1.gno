package w1

import "x/lib"

// @ ensures res == 0
func F() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	v := q.X
	// @raw package true --* acc(q.lib_T_X) && q.lib_T_X == v
	lib.Fire()
	// @raw apply true --* acc(q.lib_T_X) && q.lib_T_X == v
	return q.X - v
}
