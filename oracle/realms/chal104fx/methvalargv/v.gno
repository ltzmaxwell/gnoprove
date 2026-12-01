// PKGPATH: gno.land/r/gnoprove/realms/chal104fmethvalargv

// @ invariant sum(tree) == total
package chal104fmethvalargv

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

type box struct{ t *avl.Tree }

func (b *box) get() *avl.Tree { return b.t }

var pub *avl.Tree

func run(f func() *avl.Tree) { pub = f() }

func Touch(cur realm) {
	run((&box{t: tree}).get)
}

func Ledger() *avl.Tree {
	return pub
}
