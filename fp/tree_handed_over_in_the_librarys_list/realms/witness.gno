// PKGPATH: gno.land/r/demo/treehandedoverinthelibraryslist
package treehandedoverinthelibraryslist

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

// @ ensures result != 2
func F(cur realm) int {
	t := avl.NewTree()
	k := num.L{t}.Keeper()
	k.Put("a", "x")
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
