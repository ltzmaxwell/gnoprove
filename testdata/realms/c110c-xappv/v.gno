// PKGPATH: gno.land/r/gnoprove/realms/c110cxappv

// @ invariant sum(tree) == total
package c110cxappv

import "gno.land/p/nt/avl/v0"

// @ use "avl/ledger"

type inner struct{ T *avl.Tree }
type box struct{ S []inner }
var g = &box{}

var tree *avl.Tree = avl.NewTree()

var total int64

func Keep(cur realm) {
	g.S = append(g.S, inner{T: tree})
}

func Ledger() *box { return g }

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
