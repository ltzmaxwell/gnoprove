// PKGPATH: gno.land/r/gnoprove/golden/crossrealmb

// Realm B: it calls A's exported crossing function and reads A's count.
package crossrealmb

import a "gno.land/r/gnoprove/golden/crossrealm"

func Pay(cur realm) int {
	a.Deposit(cross(cur), 5)
	return a.Count()
}
