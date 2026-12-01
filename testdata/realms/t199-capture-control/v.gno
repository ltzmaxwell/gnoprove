// PKGPATH: gno.land/r/gnoprove/realms/t199capturecontrol
// T199 control: a captured function value not named after a model word stays
// an honest undeclared call, exactly as it did before the gate.
package t199capturecontrol

import "chain/runtime/unsafe"

func Check(cur realm, g func() realm) {
	cross(cur)
	r := unsafe.CurrentRealm()
	f := func() {
		_ = g
		_ = r
		// @ assert g() == r
	}
	f()
	_ = r
	_ = g
}
