// PKGPATH: gno.land/r/demo/rulekeptafteralibrarywritesanelement
package rulekeptafteralibrarywritesanelement

import "gno.land/p/demo/num"

// @ invariant x0 != nil && acc(x0.N) && x0.N == 0
var x0 = &num.Box{}

// @ ensures result == 0
func F(cur realm) int {
	num.SetL([]*num.Box{x0})
	return x0.N
}
