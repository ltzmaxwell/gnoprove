// PKGPATH: gno.land/r/gnoprove/realms/c115freshbad

// Set stores a tree a caller passes, on the T115 premise; Reset stores one
// another realm hands back, which the premise does not cover.
// @ invariant sum(tree) == total
package c115freshbad

import (
	"gno.land/p/nt/avl/v0"
	"gno.land/r/gnoprove/realms/c115helper"
)

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var view *avl.Tree = avl.NewTree()

var total int64

func Set(cur realm, t *avl.Tree) {
	tree = t
	total = 0
}

func Reset(cur realm) {
	tree = c115helper.Make(cross(cur))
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

