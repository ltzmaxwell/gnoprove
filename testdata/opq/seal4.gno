package seal4

import "x/lib"

// A sealed value stored in an any and in a slice: the sealed element walk
// contributes nothing, but q's own reach still forgets q (T235 S5).
// @ ensures res0 == 0
func F() int {
	xs := []*lib.Box{lib.NewBox()}
	var a any = xs[0]
	b := xs[0]
	q := &lib.T{}
	b.Put(q)
	v := q.X
	b.Poke()
	_ = a
	return q.X - v
}
