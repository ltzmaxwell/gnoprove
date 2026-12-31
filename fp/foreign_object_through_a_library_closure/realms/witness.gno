// PKGPATH: gno.land/r/demo/foreignobjectthroughalibraryclosure
package foreignobjectthroughalibraryclosure

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var keep map[int]*num.K

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	e := g.Eacher()
	e(func(m map[int]*num.K) { keep = m })
	oth.FM(cross(cur), keep)
	num.Set(g.Get())
	return 5
}
