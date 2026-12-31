// PKGPATH: gno.land/r/demo/treefilledbyanotherfilesmethod
package treefilledbyanotherfilesmethod

import (
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

// @ ensures result != 2
func F(cur realm, k string) int {
	t := avl.NewTree()
	w := &W{t}
	w.fill()
	v := t.Get(k)
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
