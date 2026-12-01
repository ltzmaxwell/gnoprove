package k1

import "x/lib"

/*@
assume func (b *lib.KB) Set()
  ensures true
@*/

// @ ensures res0 == 0
func F() int {
	q := &lib.T{}
	lib.Keep(q)
	q.X = 0
	b := &lib.KB{}
	b.Set_g()
	return q.X
}
