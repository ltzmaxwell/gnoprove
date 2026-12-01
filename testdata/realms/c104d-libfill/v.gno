// PKGPATH: gno.land/r/gnoprove/realms/c104dlibfillv

// Fill hands the realm's own Holder and its tree to a /p/ function with no
// contract: under the realm's context it may set h.Pub = tree (an exported
// field), and Ledger returns h, so the tree left the realm.
// @ invariant sum(tree) == total
package c104dlibfillv

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/ufmt/v0"
)

// @ use "avl/ledger"

type Holder struct {
	Pub  *avl.Tree
	priv *avl.Tree
}

var tree *avl.Tree = avl.NewTree()

var total int64

var h = &Holder{}

func Fill(cur realm) string {
	return ufmt.Sprintf("%v %v", h, tree)
}

func Ledger() *Holder {
	return h
}
