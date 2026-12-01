// PKGPATH: gno.land/r/gnoprove/realms/c104bmethvalv

// @ invariant sum(tree) == total
package c104bmethvalv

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

type W struct{ t *avl.Tree }

func (w *W) Put(k string, n int64) { w.t.Set(k, n) }

var w = &W{t: tree}

func Ledger() func(string, int64) {
	return w.Put
}
