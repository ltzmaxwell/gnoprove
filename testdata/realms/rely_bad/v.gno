// PKGPATH: gno.land/r/gnoprove/realms/relybadv

// Ledger hands the tree out, so between Bump's start and its return a holder
// may Set into it (borrow rule #2): the claim that its size is unchanged
// across the hook call fails (the rely that would keep it is T106).
package relybadv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

/*@
pure func treeSize(t *avl.Tree) int
  requires acc(Tree(t), wildcard)
{ keyCount(t) }
@*/

type Hook interface {
	Fire()
}

var tree *avl.Tree = avl.NewTree()

var hook Hook

func SetHook(cur realm, h Hook) {
	hook = h
}

func Ledger() *avl.Tree {
	return tree
}

// @ requires acc(Tree(tree))
// @ ensures  acc(Tree(tree))
// @ ensures  treeSize(tree) == old(treeSize(tree))
func Bump(cur realm) {
	if hook != nil {
		hook.Fire()
	}
}
