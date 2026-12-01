// PKGPATH: gno.land/r/gnoprove/realms/c104bmultia

// The holder. Not proved.
package c104bmultia

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c104bmultiv"
)

var held *avl.Tree

func Grab(cur realm) {
	held = v.Ledger()
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}
