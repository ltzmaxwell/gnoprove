// PKGPATH: gno.land/r/gnoprove/realms/c107clvictim

package c107clvictim

import launderattack "gno.land/p/gnoprove/fixtures/launderattack"

var held = &launderattack.Victim{}

// Ledger hands out the object the realm allocated: a caller receives a
// pointer stamped by this realm.
func Ledger() *launderattack.Victim {
	return held
}
