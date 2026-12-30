// PKGPATH: gno.land/r/demo/rulekeptafteralibrarywritesahiddenfield
package rulekeptafteralibrarywritesahiddenfield

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

var d0 *num.D

func init() {
	b := x0
	d0 = num.NewD(b)
	b.N = 0
	x0 = b
}

// @ ensures result == 0
func F(cur realm) int {
	d0.Go()
	return x0.N
}
