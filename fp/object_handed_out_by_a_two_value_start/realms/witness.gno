// PKGPATH: gno.land/r/demo/objecthandedoutbyatwovaluestart
package objecthandedoutbyatwovaluestart

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

var m = map[int]*num.Box{1: x0}
var y, ok = m[1]

func X() *num.Box { return y }

// @ ensures result == 0
func F(cur realm) int {
	return x0.N
}
