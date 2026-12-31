// PKGPATH: gno.land/r/demo/foreignobjectalibrarymakesakey
package foreignobjectalibrarymakesakey

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func LibKey(cur realm) int {
	num.Via(oth.B)
	return 5
}
