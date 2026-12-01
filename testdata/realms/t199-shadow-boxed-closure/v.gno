// PKGPATH: gno.land/r/gnoprove/realms/t199shadowboxedclosure
// T199 fix 3a: a local a lifted closure writes lives in a heap cell, so the
// currentRealm spelling is the author's function value, not the frame model.
// Read as the frame model the assert is a tautology.
package t199shadowboxedclosure

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	var currentRealm func() realm
	write := func() { currentRealm = func() realm { return unsafe.CurrentRealm() } }
	write()
	// @ assert currentRealm() == r
	_ = currentRealm
	_ = r
}
