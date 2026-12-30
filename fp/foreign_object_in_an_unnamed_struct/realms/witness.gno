// PKGPATH: gno.land/r/demo/foreignobjectinanunnamedstruct
package foreignobjectinanunnamedstruct

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	v := &num.P{}
	v.Put(oth.B)
	num.Set([]*num.P{v})
	return 5
}
