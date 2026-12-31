// PKGPATH: gno.land/r/demo/foreignobjectfromatwovaluestart
package foreignobjectfromatwovaluestart

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var x any = oth.B
var g, ok = x.(*num.Box)

// @ ensures result == 5
func F(cur realm) int {
	num.Set(g)
	return 5
}
