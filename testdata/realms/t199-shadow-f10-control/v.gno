// PKGPATH: gno.land/r/gnoprove/realms/t199shadowf10control
// T199 fix 10 F10 control: the same malformed opener without a trailing real
// block still refuses `not closed with '@*/'`.
package t199shadowf10control

import "chain/runtime/unsafe"

// @ use "std/realm"

/*@ // see */

func Check(cur realm) {
	cross(cur)
	a := unsafe.OriginCaller()
	// @ assert originCaller() == a
	_ = a
}
