// The holder. Not proved.
package c104cptrstorea

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c104cptrstorev"
)

var held *avl.Tree

func Grab(cur realm) {
	held = v.Ledger()
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}
