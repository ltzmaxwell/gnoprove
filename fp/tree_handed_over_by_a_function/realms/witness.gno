// PKGPATH: gno.land/r/demo/treehandedoverbyafunction
package treehandedoverbyafunction

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

// @ ensures result != 2
func F(cur realm) int {
	t := avl.NewTree()
	num.Do(func() *avl.Tree { return t })
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
