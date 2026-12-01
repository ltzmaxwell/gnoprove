package k3

import "x/lib"

/*@
assume func (b *lib.KC) Set_g()
  ensures true
@*/

func helper() {
	b := &lib.KC{}
	b.Set()
}

// @ ensures res0 == 0
func F() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	helper()
	return q.X
}
