// PKGPATH: gno.land/r/demo/rulekeptoveraboxputinalentcell
package rulekeptoveraboxputinalentcell

import (
	"gno.land/p/demo/num"
)

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 *num.Box

var g = num.NewT()

func init() {
	x0 = &num.Box{}
	a := &num.Box{}
	c := g.Cell()
	c.Put(a)
	a.N = 0
	x0 = a
}

func G(cur realm) { g.SetAll() }

// @ ensures result == 0
func F(cur realm) int { return x0.N }
