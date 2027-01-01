// PKGPATH: gno.land/r/demo/onecallgivesallthearguments
package onecallgivesallthearguments

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

func two(t *avl.Tree) (*avl.Tree, any) { return t, "x" }

// @ ensures result != 2
func F() int {
	t := avl.NewTree()
	num.Write(two(t))
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
