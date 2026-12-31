// PKGPATH: gno.land/r/demo/foreignobjectthroughastructreceiver
package foreignobjectthroughastructreceiver

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	oth.FM(cross(cur), num.W{g}.Map())
	num.Set(g.Get())
	return 5
}
