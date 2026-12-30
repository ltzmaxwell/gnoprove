// PKGPATH: gno.land/r/demo/foreignobjectdeepinalibrarylist
package foreignobjectdeepinalibrarylist

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	l := &num.L{}
	l.Push(oth.B)
	num.Set(l)
	return 5
}
