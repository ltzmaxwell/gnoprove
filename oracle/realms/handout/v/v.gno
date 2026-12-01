// PKGPATH: gno.land/r/gnoprove/realms/handoutv

// Gap 1 (gnoprove-realms.md §3): V keeps sum(tree) == total at every entry,
// and verifies, but Ledger hands tree out; a.gno calls tree.Set with V's authority
// (borrow rule #2) with no entry of V running. oracle/realms/handout runs it.
// @ invariant sum(tree) == total
package handoutv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var total int64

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

// Ledger hands the tree out: the object of gap 1.
// @ ensures res0 == tree
func Ledger() *avl.Tree {
	return tree
}
