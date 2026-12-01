// PKGPATH: gno.land/r/gnoprove/realms/chalpagerv

// The victim hands out a pager it allocated: V-stamped.
package chalpagerv

import (
	"gno.land/p/nt/avl/pager/v0"
	"gno.land/p/nt/avl/v0"
)

var pg = pager.NewPager(avl.NewTree(), 10, false)

func Pager() *pager.Pager {
	return pg
}
