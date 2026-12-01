// PKGPATH: gno.land/r/gnoprove/realms/thirdv

// Gap 2 (gnoprove-realms.md §3), closed by T103: C (c.gno) runs the closure
// R3 (r3.gno) left in it, which re-enters V.Reset, so the static call into C
// is a re-entry point and Bump's ensures fails (third_ok: what survives).
package thirdv

import "gno.land/r/tests/vm/crossrealm"

var count int

// @ requires count < 9223372036854775807
// @ ensures  count == old(count)+1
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
