package seal2

import "x/lib"

// A sealed, self-referring foreign type: no refusal, and the named object is
// still forgotten through its own reach (T235 S2).
// @ ensures res0 == 0
func F() int {
	b := lib.NewLN()
	q := &lib.T{}
	b.Push(q)
	v := q.X
	b.PokeAll()
	return q.X - v
}
