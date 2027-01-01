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
	num.RunL(func() []func() { fs := make([]func(), 1); copy(fs, []func(){f}); return fs })
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
