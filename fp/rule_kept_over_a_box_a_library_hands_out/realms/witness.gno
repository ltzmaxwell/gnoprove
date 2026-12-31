// PKGPATH: gno.land/r/demo/rulekeptoveraboxalibraryhandsout
package rulekeptoveraboxalibraryhandsout

import (
	"gno.land/p/demo/num"
)

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 *num.Box

var q *num.T

func init() {
	x0 = &num.Box{}
	a := &num.Box{}
	q = num.NewT(a)
	a.N = 0
	x0 = a
}

func G(cur realm) { num.SetX(q.Out()) }

// @ ensures result == 0
func F(cur realm) int { return x0.N }
