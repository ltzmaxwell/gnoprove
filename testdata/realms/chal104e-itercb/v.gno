// PKGPATH: gno.land/r/gnoprove/realms/c104eitercbv

// @ invariant sum(tree) == total
package c104eitercbv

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

var idx = avl.NewTree()

func init() {
	idx.Set("t", tree)
}

func Ledger() *avl.Tree {
	var out *avl.Tree
	idx.Iterate("", "", func(k string, v any) bool {
		out = v.(*avl.Tree)
		return true
	})
	return out
}
