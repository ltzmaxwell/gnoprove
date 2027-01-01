// PKGPATH: gno.land/r/demo/printedobjectholdsafunctioninanany
package printedobjectholdsafunctioninanany

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var keep *avl.Tree

func Get() *avl.Tree { return keep }

// @ ensures result != 2
func F(cur realm, k *num.K) int {
	t := avl.NewTree()
	keep = t
	println(k)
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
