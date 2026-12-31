// PKGPATH: gno.land/r/demo/objecthandedoutinsidealibrarystruct
package objecthandedoutinsidealibrarystruct

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

func X() *num.Box {
	b := &num.Box{}
	x0 = b
	h := num.MkH(b).B
	x0 = b
	b.N = 0
	return h
}

// @ ensures result == 0
func F(cur realm) int {
	return x0.N
}
