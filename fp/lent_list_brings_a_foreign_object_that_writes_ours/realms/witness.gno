// PKGPATH: gno.land/r/demo/lentlistbringsaforeignobjectthatwritesours
package lentlistbringsaforeignobjectthatwritesours

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var b num.Box

// @ ensures result == 5
func F(cur realm) int {
	num.NewL(oth.D).Run(&b)
	return 5
}
