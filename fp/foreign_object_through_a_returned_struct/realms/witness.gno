// PKGPATH: gno.land/r/demo/foreignobjectthroughareturnedstruct
package foreignobjectthroughareturnedstruct

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	r := g.Wrap()
	oth.FK(cross(cur), r.K)
	num.Set(g.Get())
	return 5
}
