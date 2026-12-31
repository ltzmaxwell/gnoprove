// PKGPATH: gno.land/r/demo/foreignobjectthroughalibrarymethodvalue
package foreignobjectthroughalibrarymethodvalue

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func F(cur realm) int {
	g := num.NewK(&num.Box{})
	q := &num.Q{}
	num.Do(q, g)
	oth.FM(cross(cur), q.Out())
	num.Set(g.Get())
	return 5
}
