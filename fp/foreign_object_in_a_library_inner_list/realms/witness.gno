// PKGPATH: gno.land/r/demo/foreignobjectinalibraryinnerlist
package foreignobjectinalibraryinnerlist

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

type mine struct{}

func (mine) Get() *num.Box { return oth.B }

// @ ensures result == 5
func BagSlice(cur realm) int {
	g := num.NewBs()
	g.Put(oth.B)
	num.SetAll([]*num.Box{g.Get()})
	return 5
}
