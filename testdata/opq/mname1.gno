package k2

import "x/lib"

/*@
assume func (b *lib.KC) Set_g()
  ensures true
@*/

// @ ensures res0 == 0
func F() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	b := &lib.KC{}
	b.Set()
	return q.X
}
