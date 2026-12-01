// PKGPATH: gno.land/r/gnoprove/realms/c104bkeepfieldv

// @ invariant sum(tree) == total
package c104bkeepfieldv

import (
	"gno.land/p/nt/avl/v0"

	c1 "gno.land/r/gnoprove/realms/c104bkeepc1"
)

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

type Holder struct{ X *avl.Tree }

var h = Holder{X: tree}

func Share(cur realm) {
	c1.Keep(cross, h.X)
}
