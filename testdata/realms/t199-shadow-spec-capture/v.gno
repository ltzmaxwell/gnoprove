// PKGPATH: gno.land/r/gnoprove/realms/t199shadowspeccapture
// T199 fix 4: an enclosing parameter named only from a literal's spec is the
// author's value; reading it as the frame model proves a tautology.
package t199shadowspeccapture

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm, originCaller func() []int) {
	cross(cur)
	a := unsafe.OriginCaller()
	f := func() {
		// @ assert originCaller() == originCaller()
		_ = a
	}
	f()
	_ = a
}
