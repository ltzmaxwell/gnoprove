// PKGPATH: gno.land/r/demo/namedresultwrittenbyadeferredcall
package namedresultwrittenbyadeferredcall

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.Id(oth.B)
	return 5
}
