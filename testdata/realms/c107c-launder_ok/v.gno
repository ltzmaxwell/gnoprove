// PKGPATH: gno.land/r/gnoprove/realms/c107clok

package c107clok

import (
	launderattack "gno.land/p/gnoprove/fixtures/launderattack"
	victim "gno.land/r/gnoprove/realms/c107clvictim"
)

// Own passes an object this realm allocated: the write is this realm own,
// so the call need not assert.
func Own(cur realm) {
	h := launderattack.Holder{}
	launderattack.Fill(&h, int64(7))
}

// Read passes a foreign pointer to a /p/ function the scan proves writes
// nothing through it, so no assertion is owed.
func Read(cur realm) {
	p := victim.Ledger()
	if launderattack.Peek(p) >= 0 {
	}
}
