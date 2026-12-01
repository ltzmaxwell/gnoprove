// PKGPATH: gno.land/r/gnoprove/realms/c122origincaller
package c122origincaller

import "chain/runtime/unsafe"

// Check pins that OriginCaller() is the ADDRESS of the chain root, not the
// root realm value (T122): the emitted Viper reads realmAddr(frameOrigin(top)).
// Two reads in one frame agree because OriginCaller is a pure function of top.
func Check(cur realm) {
	cross(cur)
	caller := unsafe.OriginCaller()
	again := unsafe.OriginCaller()
	_ = caller
	_ = again
	// @ assert caller == again
}
