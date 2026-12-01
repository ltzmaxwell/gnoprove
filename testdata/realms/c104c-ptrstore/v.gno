// PKGPATH: gno.land/r/gnoprove/realms/c104cptrstorev

// Cache writes tree into cache through a pointer to the variable; Ledger
// returns cache, so the tree left the realm: the invariant is refused.
// @ invariant sum(tree) == total
package c104cptrstorev

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var total int64

var cache *avl.Tree

func Cache(cur realm) {
	p := &cache
	*p = tree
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
	return cache
}
