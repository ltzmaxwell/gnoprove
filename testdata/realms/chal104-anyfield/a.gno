// PKGPATH: gno.land/r/gnoprove/realms/c104anya

// The holder. Not proved.
package c104anya

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c104anyv"
)

var held *avl.Tree

func Grab(cur realm) {
	held = v.Ledger().X.(*avl.Tree)
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}
