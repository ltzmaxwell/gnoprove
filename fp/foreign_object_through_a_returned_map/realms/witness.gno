// PKGPATH: gno.land/r/demo/foreignobjectthroughareturnedmap
package foreignobjectthroughareturnedmap

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	oth.FM(cross(cur), g.Map())
	num.Set(g.Get())
	return 5
}
