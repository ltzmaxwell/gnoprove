package seal3

import "x/lib"

type W struct {
	b *lib.Box
	q *lib.T
}

// The write goes through w.b to w.q's object; w.q's own reach must still
// forget it (T235 S2).
// @ ensures res0 == 0
func F() int {
	w := W{b: lib.NewBox(), q: &lib.T{}}
	w.b.Put(w.q)
	v := w.q.X
	w.b.Poke()
	return w.q.X - v
}
