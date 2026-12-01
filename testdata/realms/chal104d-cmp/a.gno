// PKGPATH: gno.land/r/gnoprove/realms/c104dcmpa

// The holder. Not proved.
package c104dcmpa

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c104dcmpv"
)

var held *avl.Tree

func Grab(cur realm) {
	held = v.Ledger()
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}
