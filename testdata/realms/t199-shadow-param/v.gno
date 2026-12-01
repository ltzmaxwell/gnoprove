// PKGPATH: gno.land/r/gnoprove/realms/t199shadowparam
// T199 F1: a parameter named currentRealm is the user's binding. Read as the
// frame model the assert below is trivially true; the parameter can be nil.
package t199shadowparam

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm, currentRealm func() realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	// @ assert currentRealm() == r
	_ = r
}
