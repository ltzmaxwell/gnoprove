package seal1

import "x/lib"

// A false claim: the object put in the box is also a local, so the opaque
// call must reach it through that local (T235 S2).
// @ ensures res0 == 0
func F() int {
	b := lib.NewBox()
	q := &lib.T{}
	b.Put(q)
	v := q.X
	b.Poke()
	return q.X - v
}
