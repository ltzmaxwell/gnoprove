// PKGPATH: gno.land/r/gnoprove/realms/c110bexposure

// The tree goes into a struct held by value inside g (g.In.T); Ledger hands
// g out, so a holder reaches the tree: the invariant over it is refused.
// @ invariant sum(tree) == total
package c110bexposure

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type inner struct {
	T *avl.Tree
}

type box struct {
	In inner
}

var tree *avl.Tree = avl.NewTree()

var total int64

var g = &box{}

func Keep(cur realm) {
	g.In.T = tree
}

func Ledger() *box {
	return g
}
