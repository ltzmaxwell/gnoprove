package ok2

import "x/lib"

// (a) a return inside a plain search loop keeps the parameter's cell.
// @ requires acc(q.X)
// @ ensures acc(q.X) && q.X == old(q.X)
func Search(q *lib.T) {
	// @ invariant acc(q.X) && q.X == old(q.X)
	for i := 0; i < 3; i++ {
		if q.X == 1 {
			return
		}
	}
}

// (b) after an opaque call only the permission is still true.
// @ requires acc(q.X)
// @ ensures acc(q.X)
func KeepOnly(q *lib.T) {
	lib.Keep(q)
	for i := 0; i < 1; i++ {
		lib.Fire()
		return
	}
}

// (c) an opaque loop that exits normally, then a value written after it.
// @ ensures res == 0
func AfterLoop() (res int) {
	q := &lib.T{}
	lib.Keep(q)
	for i := 0; i < 1; i++ {
		lib.Fire()
	}
	q.X = 0
	return q.X
}
