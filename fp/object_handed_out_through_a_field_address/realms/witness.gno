// PKGPATH: gno.land/r/demo/objecthandedoutthroughafieldaddress
package objecthandedoutthroughafieldaddress

import "gno.land/p/demo/num"

type my struct {
	b *num.Box
	n int
}

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

func X() *num.Box {
	b := &num.Box{}
	x0 = b
	h := &my{}
	num.Load(&h.b, b)
	x0 = b
	b.N = 0
	return h.b
}

// @ ensures result == 0
func F(cur realm) int {
	return x0.N
}
