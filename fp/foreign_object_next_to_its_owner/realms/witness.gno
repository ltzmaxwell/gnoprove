// PKGPATH: gno.land/r/demo/foreignobjectnexttoitsowner
package foreignobjectnexttoitsowner

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	v := oth.B.Same()
	num.Set([]*num.P{v})
	return 5
}
