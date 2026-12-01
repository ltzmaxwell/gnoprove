// PKGPATH: gno.land/r/gnoprove/realms/t199shadowloopinit
// T199 fix 6 F1: a loop-init local is the author's binding, never the
// realm-context frame model, though the invariant is translated first.
package t199shadowloopinit

import "chain/runtime/unsafe"

// @ use "std/realm"

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ invariant originCaller() == a
	for originCaller := a; originCaller == a; originCaller = a {
	}
	_ = a
}
