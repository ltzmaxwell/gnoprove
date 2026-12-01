// PKGPATH: gno.land/r/gnoprove/realms/handoutstorev

// Ledger hands the tree out and Add stores the /p/ box into it, so the box
// left the realm too (a holder of the tree reaches it): the invariant over it
// is refused.
// @ invariant box.Bps >= 0
package handoutstorev

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/grc721/royalty/v0"
)

var tree *avl.Tree = avl.NewTree()

var box = &royalty.RoyaltyInfo{Bps: 1}

func Ledger() *avl.Tree {
	return tree
}

func Add(cur realm) {
	tree.Set("box", box)
}
