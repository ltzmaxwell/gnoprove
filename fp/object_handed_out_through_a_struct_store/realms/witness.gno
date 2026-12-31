// PKGPATH: gno.land/r/demo/objecthandedoutthroughastructstore
package objecthandedoutthroughastructstore

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

type T struct{ b *num.Box }

func X() *num.Box {
	b := &num.Box{}
	x0 = b
	h := &T{}
	a := h
	*a = T{b: b}
	x0 = b
	b.N = 0
	return h.b
}

// @ ensures result == 0
func F(cur realm) int {
	return x0.N
}
