// PKGPATH: gno.land/r/demo/constantgivesalibraryafunction
package constantgivesalibraryafunction

import (
	"gno.land/p/demo/num"
	"gno.land/p/nt/avl/v0"
)

// @ use "avl/ledger"

var keep *avl.Tree

var cb func()

type T int

const X T = 1

func (T) Give() func() { return cb }

func Get() *avl.Tree { return keep }

func SetCb(cur realm, f func()) { cb = f }

// @ ensures result != 2
func F(cur realm, k int) int {
	t := avl.NewTree()
	keep = t
	num.Go(X)
	v := t.Get("a")
	if v == nil {
		return 0
	}
	if _, ok := v.(int64); ok {
		return 1
	}
	return 2
}
