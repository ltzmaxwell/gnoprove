// PKGPATH: gno.land/r/demo/foreignobjectinalibraryinnercell
package foreignobjectinalibraryinnercell

import (
	"gno.land/p/demo/num"
	"gno.land/r/demo/oth"
)

// @ ensures result == 5
func LibInner(cur realm) int {
	g := num.NewBag()
	g.Put(oth.B)
	g.SetAll()
	return 5
}
