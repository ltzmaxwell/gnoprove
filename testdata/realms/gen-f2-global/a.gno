// PKGPATH: gno.land/r/gnoprove/gen/g421a

// The holder. Not proved.
package g421a

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/gen/g421v"
)

var held *avl.Tree

func Grab(cur realm) {
	x0 := v.Ledger()
	x1 := x0()
	held = x1
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}

func Sum() int64 {
	s := int64(0)
	held.Iterate("", "", func(_ string, x any) bool {
		s += x.(int64)
		return false
	})
	return s
}
