// PKGPATH: gno.land/r/demo/callersfunctionthroughthelibraryslist
package callersfunctionthroughthelibraryslist

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var V *num.K

// @ ensures result != 2
func F(cur realm, f func()) int {
	t := avl.NewTree()
	l := num.L{t}
	V = l.Keeper()
	f()
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
