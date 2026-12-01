// PKGPATH: gno.land/r/gnoprove/realms/t199shadowglobal
// T199 F1: a package-level currentRealm is the user's binding. Read as the
// frame model the assert below is trivially true; the binding is nil on the VM.
package t199shadowglobal

import "chain/runtime/unsafe"

// @ use "std/realm"

var currentRealm func() realm

func Check(cur realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	// @ assert currentRealm() == r
	_ = r
}
