// PKGPATH: gno.land/r/demo/callbackstorescodethroughahelper
package callbackstorescodethroughahelper

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var keep *avl.Tree

func Get() *avl.Tree { return keep }

// @ requires acc(k.F)
// @ ensures acc(k.F)
func put(k *num.K, f func()) { k.F = f }

// @ ensures result != 2
func F(cur realm, f func()) int {
	t := avl.NewTree()
	keep = t
	num.RunK(func() *num.K { k := &num.K{}; put(k, f); return k })
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
