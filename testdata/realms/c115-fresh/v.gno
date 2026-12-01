// PKGPATH: gno.land/r/gnoprove/realms/c115fresh

// Set stores a tree the caller passes: the premise (T115) is that it is
// fresh, so it becomes this realm's on storage and the invariant holds.
// Ledger returns a second tree, so the premised one never leaves the realm.
// @ invariant sum(tree) == total
package c115fresh

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var view *avl.Tree = avl.NewTree()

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
	return view
}

