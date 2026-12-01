// PKGPATH: gno.land/r/gnoprove/realms/thirdv

// third's V with the claim that survives the re-entry at its static call into
// C: the invariant, which Reset keeps. count == old(count)+1 does not (third).
package thirdv

import "gno.land/r/tests/vm/crossrealm"

// @ invariant count >= 0
var count int

// @ requires count < 9223372036854775807
func Bump(cur realm) {
	count++
	crossrealm.ExecuteClosureCross(cross(cur))
}

// @ ensures count == 0
func Reset(cur realm) {
	count = 0
}

// @ ensures res0 == count
func Count() int {
	return count
}
