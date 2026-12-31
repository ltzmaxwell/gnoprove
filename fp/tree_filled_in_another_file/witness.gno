// PKGPATH: gno.land/r/demo/treefilledinanotherfile
package treefilledinanotherfile

import (
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

// @ ensures result != 2
func F(cur realm, k string) int {
	t := avl.NewTree()
	keep = t
	fill()
	v := t.Get(k)
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
