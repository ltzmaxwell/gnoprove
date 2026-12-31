// PKGPATH: gno.land/r/demo/foreignobjectthroughacallbackinamap
package foreignobjectthroughacallbackinamap

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

var keep map[int]*num.K

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	h := &num.H{}
	h.On(func(m map[int]*num.K) { keep = m })
	h.Fire(g)
	oth.FM(cross(cur), keep)
	num.Set(g.Get())
	return 5
}
