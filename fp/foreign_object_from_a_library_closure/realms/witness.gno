// PKGPATH: gno.land/r/demo/foreignobjectfromalibraryclosure
package foreignobjectfromalibraryclosure

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var keep map[int]*num.K

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	f := g.Mapper()
	keep = f()
	oth.FM(cross(cur), keep)
	num.Set(g.Get())
	return 5
}
