// PKGPATH: gno.land/r/gnoprove/realms/t199shadowcapture
// T199 F1b: a parameter named currentRealm captured by a lifted closure is
// the author's function value, not the frame model. Read as the frame model
// the assert below is a tautology; the parameter can be nil.
package t199shadowcapture

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm, currentRealm func() realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	f := func() {
		_ = currentRealm
		_ = r
		// @ assert currentRealm() == r
	}
	f()
	_ = r
	_ = currentRealm
}
