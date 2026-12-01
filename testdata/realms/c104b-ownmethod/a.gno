// PKGPATH: gno.land/r/gnoprove/realms/c104bownmethoda

// The holder. Not proved.
package c104bownmethoda

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/c104bownmethodv"
)

var held *avl.Tree

func Grab(cur realm) {
	held = v.Ledger()
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}
