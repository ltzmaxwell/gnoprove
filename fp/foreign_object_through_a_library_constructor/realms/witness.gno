// PKGPATH: gno.land/r/demo/foreignobjectthroughalibraryconstructor
package foreignobjectthroughalibraryconstructor

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewT(oth.B)
	g.SetAll()
	return 5
}
