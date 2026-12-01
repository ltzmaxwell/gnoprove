// PKGPATH: gno.land/r/gnoprove/realms/c107clrecv

package c107clrecv

import (
	launderattack "gno.land/p/gnoprove/fixtures/launderattack"
	victim "gno.land/r/gnoprove/realms/c107clvictim"
)

// Attack hands a pointer it received from another realm to a /p/ method on
// an own literal receiver: the receiver does not borrow (row 6), so the
// callee writes the argument under this realm ctx and the VM panics.
func Attack(cur realm) {
	p := victim.Ledger()
	h := launderattack.Holder{}
	h.Tamper(p, int64(7))
}
