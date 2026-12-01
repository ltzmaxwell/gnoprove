// PKGPATH: gno.land/r/gnoprove/realms/c110dxpheld

// The tree sits behind a field of a /p/ object V allocated and hands out:
// a holder reaches it (and may swap it): the invariant over it is refused.
// @ invariant sum(tree) == total
package c110dxpheld

import (
	"gno.land/p/nt/avl/pager/v0"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var total int64

type box struct{ P *pager.Pager }

var g = &box{P: &pager.Pager{Tree: tree}}

func Held() *pager.Pager {
	return g.P
}
