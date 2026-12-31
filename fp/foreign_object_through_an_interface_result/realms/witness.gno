// PKGPATH: gno.land/r/demo/foreignobjectthroughaninterfaceresult
package foreignobjectthroughaninterfaceresult

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	var i num.Mapper = g
	oth.FM(cross(cur), i.Map())
	num.Set(g.Get())
	return 5
}
