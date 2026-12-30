// PKGPATH: gno.land/r/demo/objecthandedoutafteralibrarykeepsit
package objecthandedoutafteralibrarykeepsit

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

func X() *num.Box {
	b := &num.Box{}
	x0 = b
	h := &num.Hold{}
	h.Put(b)
	x0 = b
	b.N = 0
	return h.B
}

// @ ensures result == 0
func F(cur realm) int {
	return x0.N
}
