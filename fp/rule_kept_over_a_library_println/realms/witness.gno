// PKGPATH: gno.land/r/demo/rulekeptoveralibraryprintln
package rulekeptoveralibraryprintln

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 *num.C

var q *num.Q

func init() {
	x0 = &num.C{}
	c := &num.C{}
	q = num.NewQ(c)
	c.N = 0
	x0 = c
}

func G(cur realm) { q.Bump() }

// @ ensures result == 0
func F(cur realm) int { return x0.N }
