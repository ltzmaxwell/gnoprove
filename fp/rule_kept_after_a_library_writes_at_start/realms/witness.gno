// PKGPATH: gno.land/r/demo/rulekeptafteralibrarywritesatstart
package rulekeptafteralibrarywritesatstart

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

func init() {
	b := x0
	d := num.NewD(b)
	b.N = 0
	x0 = b
	d.Go()
}

// @ ensures result == 0
func F(cur realm) int { return x0.N }
