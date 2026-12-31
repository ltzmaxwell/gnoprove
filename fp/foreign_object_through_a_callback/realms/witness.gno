// PKGPATH: gno.land/r/demo/foreignobjectthroughacallback
package foreignobjectthroughacallback

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var keep map[int]*num.K

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	g.Each(func(m map[int]*num.K) { keep = m })
	oth.FM(cross(cur), keep)
	num.Set(g.Get())
	return 5
}
