// PKGPATH: gno.land/r/demo/callbackcopiescodeintoalist
package callbackcopiescodeintoalist

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var keep *avl.Tree

func Get() *avl.Tree { return keep }

// @ ensures result != 2
func F(cur realm, f func()) int {
	t := avl.NewTree()
	keep = t
	num.Fill(func(fs []func()) { copy(fs, []func(){f}) })
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
