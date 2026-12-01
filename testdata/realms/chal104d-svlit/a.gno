// PKGPATH: gno.land/r/gnoprove/realms/c104dsvlita

// The holder. Not proved.
package c104dsvlita

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c104dsvlitv"
)

var held *avl.Tree

func Grab(cur realm) {
	held = v.Ledger()
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}
