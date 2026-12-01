// PKGPATH: gno.land/r/gnoprove/realms/c104dunaryv

// @ invariant sum(tree) == total
package c104dunaryv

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

var pub *avl.Tree

func keep(t *avl.Tree) bool {
	pub = t
	return true
}

func Touch(cur realm) {
	if !keep(tree) {
		panic("no")
	}
}

func Ledger() *avl.Tree {
	return pub
}
