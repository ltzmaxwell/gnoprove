// PKGPATH: gno.land/r/demo/treehandedoverasany
package treehandedoverasany

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

// @ ensures result != 2
func F(cur realm) int {
	t := avl.NewTree()
	k := &num.K{X: t}
	k.Go()
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
