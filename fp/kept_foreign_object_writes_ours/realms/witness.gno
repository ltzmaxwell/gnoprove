// PKGPATH: gno.land/r/demo/keptforeignobjectwritesours
package keptforeignobjectwritesours

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var b num.Box

// @ ensures result == 5
func F(cur realm) int {
	num.NewT(oth.D).Run(&b)
	return 5
}
