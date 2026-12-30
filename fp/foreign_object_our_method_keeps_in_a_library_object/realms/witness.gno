// PKGPATH: gno.land/r/demo/foreignobjectourmethodkeepsinalibraryobject
package foreignobjectourmethodkeepsinalibraryobject

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type V struct{}

func (V) Visit(b *num.Box) {
	k := num.NewK(b)
	k.Set()
}

// @ ensures result == 5
func F(cur realm) int {
	oth.Each(V{})
	return 5
}
