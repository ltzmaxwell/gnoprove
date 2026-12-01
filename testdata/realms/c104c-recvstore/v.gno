// PKGPATH: gno.land/r/gnoprove/realms/c104crecvstorev

// Put hands the box Ledger returns to a /p/ method of tree that has no
// contract: it may store tree inside the box, so the tree left the realm.
// @ invariant ready(tree)
package c104crecvstorev

import (
	"gno.land/p/nt/bptree/v0"
	"gno.land/p/nt/grc721/royalty/v0"
)

/*@
pure func ready(t *bptree.BPTree) bool
@*/

var tree = bptree.NewBPTree32()

var box = &royalty.RoyaltyInfo{Bps: 1}

func Ledger() *royalty.RoyaltyInfo {
	return box
}

func Put(cur realm) {
	tree.Set("k", box)
}
