// PKGPATH: gno.land/r/demo/callbackstoresaforeignobject
package callbackstoresaforeignobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	num.X(func(h *num.Hold) { h.Put(oth.B) })
	return 5
}
