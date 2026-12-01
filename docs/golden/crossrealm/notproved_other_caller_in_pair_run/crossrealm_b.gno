// This directory is NOT a broken twin: the tool ACCEPTS it in the two-realm
// run because of a known defect (it assumes the only caller is the realm in
// the same directory); it is here to show what that run does not cover.
// PKGPATH: gno.land/r/gnoprove/golden/crossrealmb

// Realm B: it calls A's exported crossing function and reads A's count.
package crossrealmb

import a "gno.land/r/gnoprove/golden/crossrealm"

func Pay(cur realm) int {
	a.Deposit(cross(cur), 5)
	return a.Count()
}
