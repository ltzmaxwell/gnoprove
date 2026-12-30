// PKGPATH: gno.land/r/demo/foreignobjectwritesourobjectinanarray
package foreignobjectwritesourobjectinanarray

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var b = &num.Box{}

// @ ensures result == 5
func F(cur realm) int {
	oth.Q.Put([1]*num.S{&num.S{b}})
	return 5
}
