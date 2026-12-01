// PKGPATH: gno.land/r/gnoprove/realms/handouta

// The holder: stores V's tree in one call and writes it in a later one, with
// no entry of V running. Not proved; oracle/realms/handout runs it on the VM.
package handouta

import (
	"gno.land/p/nt/avl/v0"

	v "gno.land/r/gnoprove/realms/handoutv"
)

var held *avl.Tree

func Grab(cur realm) {
	held = v.Ledger()
}

func Mint(cur realm) {
	held.Set("a", int64(100))
}
