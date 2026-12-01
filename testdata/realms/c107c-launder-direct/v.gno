// PKGPATH: gno.land/r/gnoprove/realms/c107cldirect

package c107cldirect

import (
	launderattack "gno.land/p/gnoprove/fixtures/launderattack"
	victim "gno.land/r/gnoprove/realms/c107clvictim"
)

// Attack hands a pointer it received from another realm to a /p/ function
// that writes through it: the VM panics.
func Attack(cur realm) {
	p := victim.Ledger()
	launderattack.TamperDirect(p, int64(7))
}
