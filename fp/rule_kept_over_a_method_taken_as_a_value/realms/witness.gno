// PKGPATH: gno.land/r/demo/rulekeptoveramethodtakenasavalue
package rulekeptoveramethodtakenasavalue

import (
	"gno.land/p/demo/num"
)

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 *num.C

var q = num.NewQ()

func init() {
	x0 = &num.C{}
	c := &num.C{}
	num.Do(q, c)
	c.N = 0
	x0 = c
}

func G(cur realm) { q.Bump() }

// @ ensures result == 0
func F(cur realm) int { return x0.N }
