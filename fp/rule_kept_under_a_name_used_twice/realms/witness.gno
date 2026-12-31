// PKGPATH: gno.land/r/demo/rulekeptunderanameusedtwice
package rulekeptunderanameusedtwice

import (
	"gno.land/p/demo/num"
)

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 *num.Box

var g = num.NewBag()

func init() {
	x0 = &num.Box{}
	a := &num.Box{}
	g.Put(a)
	a.N = 0
	x0 = a
}

func NameClash(cur realm) {
	_ = func(b int) int { return b }
	b := x0
	num.SetAll([]*num.Box{&num.Box{}, b})
}

// @ ensures result == 0
func F(cur realm) int { return x0.N }
