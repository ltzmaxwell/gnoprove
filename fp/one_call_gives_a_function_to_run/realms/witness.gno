// PKGPATH: gno.land/r/demo/onecallgivesafunctiontorun
package onecallgivesafunctiontorun

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

func two(f func()) (func(), int) { return f, 1 }

var keep *avl.Tree

func Get() *avl.Tree { return keep }

// @ ensures result != 2
func F(cur realm, f func()) int {
	t := avl.NewTree()
	keep = t
	num.Run(two(f))
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
