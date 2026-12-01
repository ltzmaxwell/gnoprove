// PKGPATH: gno.land/r/gnoprove/realms/c115freshv

// Set stores the tree a caller passes; Add is V's own later write. The
// T115 premise: a fresh tree becomes V's on storage, so Add may write it.
// @ invariant sum(tree) == total
package c115freshv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var total int64

func Set(cur realm, t *avl.Tree) {
	tree = t
	total = 0
}

// @ requires n >= 0 && total+n <= 9223372036854775807
// @ requires bal(tree, key)+n <= 9223372036854775807
// @ ensures  bal(tree, key) == old(bal(tree, key))+n
func Add(cur realm, key string, n int64) {
	prev := int64(0)
	if v := tree.Get(key); v != nil {
		prev = v.(int64)
	}
	tree.Set(key, prev+n)
	total += n
}

// @ ensures res0 == total
func Total() int64 {
	return total
}

func Ledger() *avl.Tree {
	return tree
}
