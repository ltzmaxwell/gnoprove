// PKGPATH: gno.land/r/gnoprove/realms/tinvewv

// Make returns a Holder that points at the realm's tree, so the tree left the
// realm through it: the type invariant over r.Tree is refused.
package tinvewv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type Holder struct {
	Tree *avl.Tree
}

// @ invariant Holder(r): sum(r.Tree) >= 0

var tree *avl.Tree = avl.NewTree()

func Make() *Holder {
	return &Holder{Tree: tree}
}
