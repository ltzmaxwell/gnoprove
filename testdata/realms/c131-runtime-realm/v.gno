// PKGPATH: gno.land/r/gnoprove/realms/c131runtimerealm
package c131runtimerealm

import "chain/runtime/unsafe"

// Check pins that a local from CurrentRealm() is the realm Ref (T131), so
// its classification methods never name the runtime_Realm_v value struct.
func Check(cur realm) {
	rc := unsafe.CurrentRealm()
	_ = rc.IsCode()
	_ = rc.IsEphemeral()
	// @ assert true
}
