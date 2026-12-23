// @ invariant sum(tree) == total
package main

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

var tree *avl.Tree = avl.NewTree()

var total int64

// @ requires n >= 0 && total+n <= 9223372036854775807
// @ requires bal(tree, key)+n <= 9223372036854775807
func Add(cur realm, key string, n int64) {
	prev := int64(0)
	if v := tree.Get(key); v != nil {
		prev = v.(int64)
	}
	tree.Set(key, prev+n)
	total += n
}

// @ ensures res0 == sum(tree)
func Total() int64 { return total }

type held any

// Ledger hands the tree out, through a local named like the type held.
func Ledger() *avl.Tree {
	var held any = tree
	switch v := held.(type) {
	case *avl.Tree:
		return v
	}
	return nil
}
