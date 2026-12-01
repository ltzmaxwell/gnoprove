// PKGPATH: gno.land/r/gnoprove/realms/t199realmctxbad
// T199 RED: a specification cannot call unsafe.CurrentRealm(), which has no
// pure contract; the spec-model function is the supported route.
package t199realmctxbad

import "chain/runtime/unsafe"

// @ use "std/realm"

// @ requires callerOf(unsafe.CurrentRealm()) == callerOf(unsafe.PreviousRealm())
func F() {
	_ = unsafe.CurrentRealm()
}
